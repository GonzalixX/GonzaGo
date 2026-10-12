package db

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/lib/pq"
)

type DB struct {
	sql *sql.DB
}

type GameRecord struct {
	BlackPlayerID string
	WhitePlayerID string
	WinnerColor   string
	BoardSize     int
	Komi          float64
	BlackScore    float64
	WhiteScore    float64
}

type PlayerStat struct {
	ID          string `json:"-"` // internal account ID, not exposed by /api/stats
	Name        string
	GamesPlayed int
	Wins        int
}

// Open opens a Neon PostgreSQL connection and runs auto-migration.
func Open(dsn string) (*DB, error) {
	sqlDB, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(5)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)
	db := &DB{sql: sqlDB}
	return db, db.migrate()
}

// Close closes the database connection.
func (db *DB) Close() error {
	return db.sql.Close()
}

func (db *DB) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id         TEXT PRIMARY KEY,
			name       TEXT NOT NULL,
			email      TEXT UNIQUE NOT NULL,
			created_at TIMESTAMPTZ DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS games (
			id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			black_player_id TEXT REFERENCES users(id),
			white_player_id TEXT REFERENCES users(id),
			winner_color    TEXT CHECK (winner_color IN ('black', 'white', 'draw')),
			board_size      INT NOT NULL,
			komi            REAL NOT NULL,
			black_score     REAL,
			white_score     REAL,
			ended_at        TIMESTAMPTZ DEFAULT NOW()
		)`,
	}
	for _, stmt := range stmts {
		if _, err := db.sql.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// ValidateSession looks up a Neon Auth session token and returns the user's details.
// Neon Auth (Better Auth) stores sessions in neon_auth.session and users in neon_auth."user".
func (db *DB) ValidateSession(token string) (userID, email, name string, err error) {
	row := db.sql.QueryRow(`
		SELECT s."userId", u.email, u.name
		FROM neon_auth.session s
		JOIN neon_auth."user" u ON u.id = s."userId"
		WHERE s.token = $1 AND s."expiresAt" > NOW()
	`, token)
	err = row.Scan(&userID, &email, &name)
	if err == sql.ErrNoRows {
		return "", "", "", fmt.Errorf("invalid or expired session")
	}
	return userID, email, name, err
}

// UpsertUser creates or updates a user row. Safe to call on every login.
func (db *DB) UpsertUser(id, name, email string) error {
	_, err := db.sql.Exec(`
		INSERT INTO users (id, name, email) VALUES ($1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET name = $2, email = $3
	`, id, name, email)
	return err
}

// SaveGame records a completed game. Fire-and-forget safe (call in a goroutine).
func (db *DB) SaveGame(g GameRecord) error {
	_, err := db.sql.Exec(`
		INSERT INTO games (black_player_id, white_player_id, winner_color, board_size, komi, black_score, white_score)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, g.BlackPlayerID, g.WhitePlayerID, g.WinnerColor, g.BoardSize, g.Komi, g.BlackScore, g.WhiteScore)
	return err
}

type TopWinner struct {
	Name string `json:"name"`
	Wins int    `json:"wins"`
}

type OpponentRecord struct {
	Name       string `json:"name"`
	TotalGames int    `json:"total_games"`
	MyWins     int    `json:"my_wins"`
	MyLosses   int    `json:"my_losses"`
}

// GetTopWinners returns the top n players ordered by wins (only players with ≥1 win).
func (db *DB) GetTopWinners(limit int) ([]TopWinner, error) {
	rows, err := db.sql.Query(`
		SELECT u.name,
			COUNT(CASE
				WHEN (g.black_player_id = u.id AND g.winner_color = 'black')
				  OR (g.white_player_id = u.id AND g.winner_color = 'white')
				THEN 1 END) AS wins
		FROM users u
		JOIN games g ON u.id IN (g.black_player_id, g.white_player_id)
		GROUP BY u.id, u.name
		HAVING COUNT(CASE
			WHEN (g.black_player_id = u.id AND g.winner_color = 'black')
			  OR (g.white_player_id = u.id AND g.winner_color = 'white')
			THEN 1 END) > 0
		ORDER BY wins DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TopWinner
	for rows.Next() {
		var w TopWinner
		if err := rows.Scan(&w.Name, &w.Wins); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// GetMyOpponents returns the top n opponents the given user has played most against,
// with total games and the user's win/loss record vs each opponent.
func (db *DB) GetMyOpponents(userID string, limit int) ([]OpponentRecord, error) {
	rows, err := db.sql.Query(`
		SELECT
			opp.name,
			COUNT(g.id) AS total_games,
			COUNT(CASE
				WHEN (g.black_player_id = $1 AND g.winner_color = 'black')
				  OR (g.white_player_id = $1 AND g.winner_color = 'white')
				THEN 1 END) AS my_wins,
			COUNT(CASE
				WHEN (g.black_player_id = $1 AND g.winner_color = 'white')
				  OR (g.white_player_id = $1 AND g.winner_color = 'black')
				THEN 1 END) AS my_losses
		FROM games g
		JOIN users opp ON opp.id = CASE
			WHEN g.black_player_id = $1 THEN g.white_player_id
			ELSE g.black_player_id
		END
		WHERE $1 IN (g.black_player_id, g.white_player_id)
		GROUP BY opp.id, opp.name
		ORDER BY total_games DESC
		LIMIT $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OpponentRecord
	for rows.Next() {
		var o OpponentRecord
		if err := rows.Scan(&o.Name, &o.TotalGames, &o.MyWins, &o.MyLosses); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// GetStats returns per-player win statistics ordered by wins descending.
func (db *DB) GetStats() ([]PlayerStat, error) {
	rows, err := db.sql.Query(`
		SELECT
			u.id,
			u.name,
			COUNT(g.id) AS games_played,
			COUNT(CASE
				WHEN (g.black_player_id = u.id AND g.winner_color = 'black')
				  OR (g.white_player_id = u.id AND g.winner_color = 'white')
				THEN 1 END) AS wins
		FROM users u
		LEFT JOIN games g ON u.id IN (g.black_player_id, g.white_player_id)
		GROUP BY u.id, u.name
		ORDER BY wins DESC, games_played DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var stats []PlayerStat
	for rows.Next() {
		var s PlayerStat
		if err := rows.Scan(&s.ID, &s.Name, &s.GamesPlayed, &s.Wins); err != nil {
			return nil, err
		}
		stats = append(stats, s)
	}
	return stats, rows.Err()
}
