package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
)

// GonzaTheme is the Deep Violet + Neon Magenta theme for all screens.
var GonzaTheme fyne.Theme = &gonzaTheme{}

// Shared color constants used across game.go and board.go.
var (
	colPillInactive = color.RGBA{22, 14, 30, 210}   // dark violet bg, dimmed pill
	colPillActive   = color.RGBA{255, 60, 180, 90}   // visible magenta bg when active
	colNeonDim      = color.RGBA{60, 45, 80, 160}    // subtle inactive border
	colNeonBright   = color.RGBA{255, 60, 180, 255}  // full neon magenta — active border
)

type gonzaTheme struct{}

func (t *gonzaTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameBackground:
		return color.RGBA{26, 16, 32, 255} // #1a1020
	case theme.ColorNameButton:
		return color.RGBA{46, 31, 66, 255} // #2e1f42
	case theme.ColorNameDisabledButton:
		return color.RGBA{36, 24, 50, 255}
	case theme.ColorNameDisabled:
		return color.RGBA{255, 60, 180, 80}
	case theme.ColorNameForeground:
		return color.RGBA{240, 232, 255, 255} // #f0e8ff
	case theme.ColorNamePrimary:
		return color.RGBA{255, 60, 180, 255} // #ff3cb4
	case theme.ColorNameFocus:
		return color.RGBA{255, 60, 180, 200}
	case theme.ColorNameHover:
		return color.RGBA{255, 60, 180, 40}
	case theme.ColorNameInputBackground:
		return color.RGBA{46, 31, 66, 255}
	case theme.ColorNameInputBorder:
		return color.RGBA{255, 60, 180, 90}
	case theme.ColorNamePlaceHolder:
		return color.RGBA{255, 60, 180, 115}
	case theme.ColorNamePressed:
		return color.RGBA{255, 60, 180, 60}
	case theme.ColorNameScrollBar:
		return color.RGBA{255, 60, 180, 77}
	case theme.ColorNameSeparator:
		return color.RGBA{255, 60, 180, 56}
	case theme.ColorNameShadow:
		return color.RGBA{0, 0, 0, 128}
	case theme.ColorNameHeaderBackground:
		return color.RGBA{21, 13, 29, 255}
	case theme.ColorNameMenuBackground:
		return color.RGBA{26, 16, 32, 255}
	case theme.ColorNameOverlayBackground:
		return color.RGBA{26, 16, 32, 230}
	case theme.ColorNameSuccess:
		return color.RGBA{0, 220, 100, 255}
	case theme.ColorNameWarning:
		return color.RGBA{255, 200, 0, 255}
	case theme.ColorNameError:
		return color.RGBA{255, 60, 90, 255}
	default:
		return theme.DefaultTheme().Color(name, variant)
	}
}

func (t *gonzaTheme) Font(style fyne.TextStyle) fyne.Resource {
	return theme.DefaultTheme().Font(style)
}

func (t *gonzaTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}

func (t *gonzaTheme) Size(name fyne.ThemeSizeName) float32 {
	return theme.DefaultTheme().Size(name)
}

// vSpacer returns a transparent rectangle that adds a fixed vertical gap.
func vSpacer(h float32) fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(0, h))
	return r
}

// widthEnforcer returns a transparent rectangle that forces a minimum width on a VBox.
func widthEnforcer(w float32) fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(w, 0))
	return r
}

// bigTitle creates a large centered title in neon magenta, used for the GonzaGo logo.
func bigTitle(text string) *canvas.Text {
	t := canvas.NewText(text, color.RGBA{255, 60, 180, 255})
	t.TextSize = 54
	t.TextStyle = fyne.TextStyle{Bold: true}
	t.Alignment = fyne.TextAlignCenter
	return t
}

// screenSubtitle creates a small centered subtitle in muted lavender.
func screenSubtitle(text string) *canvas.Text {
	t := canvas.NewText(text, color.RGBA{240, 232, 255, 140})
	t.TextSize = 15
	t.Alignment = fyne.TextAlignCenter
	return t
}
