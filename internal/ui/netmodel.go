package ui

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gonzabobillo/gonzago/internal/katago"
)

// netModelPath is where the server serves the ownership network (a static
// file under web/). Changing the file requires changing its name, because the
// name is what both P2P clients compare before trusting each other's result.
const netModelPath = "/models/b6c96-ownership.bin"

// netModel is the dead-stone network, downloaded once per session the first
// time a game starts (never at page load) and kept in memory afterwards.
var netModel struct {
	once sync.Once
	mu   sync.Mutex
	m    *katago.Model
}

// preloadNetModel starts the download in the background. Safe to call often.
func (a *App) preloadNetModel() {
	netModel.once.Do(func() {
		go func() {
			m, err := downloadNetModel(apiBaseURL(a.ServerURL) + netModelPath)
			if err != nil {
				log.Printf("dead-stone network unavailable, using heuristic: %v", err)
				return
			}
			netModel.mu.Lock()
			netModel.m = m
			netModel.mu.Unlock()
			log.Printf("dead-stone network loaded (%s)", netModelPath)
		}()
	})
}

func downloadNetModel(url string) (*katago.Model, error) {
	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	m, err := katago.ReadBinary(resp.Body)
	// Read to EOF so closing the body doesn't abort the request.
	io.Copy(io.Discard, resp.Body) //nolint:errcheck
	return m, err
}

// loadedNetModel returns the network and its scorer ID, or nil and "" while
// it is not (yet) available.
func loadedNetModel() (*katago.Model, string) {
	netModel.mu.Lock()
	defer netModel.mu.Unlock()
	if netModel.m == nil {
		return nil, ""
	}
	return netModel.m, netModelPath
}
