package systems

import (
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// A package can ship pictures for heroes who have none of their own, one per
// value of a field (a class), in its pictures/ folder. The folder is never
// served as a folder: only the files the manifest declares are reachable, so a
// package cannot make another file public by guessing its name.

const (
	maxHeroPictures     = 40
	maxHeroPictureBytes = 512 << 10
	maxHeroMotionSpots  = 3
)

var (
	heroPictureFile = regexp.MustCompile(`^pictures/([a-z0-9][a-z0-9-]{0,63}\.webp)$`)
	heroPictureName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}\.webp$`)
)

// HeroPicturesDef is the manifest's hero_pictures block.
type HeroPicturesDef struct {
	// Field is the character field whose value picks the picture.
	Field string `json:"field"`
	// Pictures maps that field's value to its picture, whatever its case.
	Pictures map[string]HeroPictureDef `json:"pictures"`
	// None is for a hero whose field is empty. Without it, or for a value the
	// package has no picture of, the page keeps its own drawn figure.
	None *HeroPictureDef `json:"none,omitempty"`
}

// HeroPictureDef is one picture, its small still for lists and chat, and how
// the large one moves.
type HeroPictureDef struct {
	File   string         `json:"file"`
	Small  string         `json:"small,omitempty"`
	Motion *HeroMotionDef `json:"motion,omitempty"`
}

// HeroMotionDef is what moves inside a picture. A spot is x, y, reach and
// strength, as shares of the picture; a colour is red, green and blue, each 0
// to 1. The page draws it; the package only gives numbers.
type HeroMotionDef struct {
	Drift  [][4]float64 `json:"drift,omitempty"`
	Glow   [][4]float64 `json:"glow,omitempty"`
	Fog    [4]float64   `json:"fog,omitempty"`
	Spark  [3]float64   `json:"spark,omitempty"`
	Spark2 *[3]float64  `json:"spark2,omitempty"`
	Sparks float64      `json:"sparks,omitempty"`
	Rings  bool         `json:"rings,omitempty"`
	Rain   bool         `json:"rain,omitempty"`
}

// usable reports whether every number is one the drawing can take.
func (d *HeroMotionDef) usable() bool {
	if d == nil {
		return true
	}
	if len(d.Drift) > maxHeroMotionSpots || len(d.Glow) > maxHeroMotionSpots {
		return false
	}
	nums := append([]float64{d.Sparks}, d.Fog[:]...)
	nums = append(nums, d.Spark[:]...)
	if d.Spark2 != nil {
		nums = append(nums, d.Spark2[:]...)
	}
	for _, s := range append(append([][4]float64{}, d.Drift...), d.Glow...) {
		nums = append(nums, s[:]...)
	}
	for _, n := range nums {
		if math.IsNaN(n) || n < 0 || n > 2 {
			return false
		}
	}
	return true
}

// problem says why a picture can't be used, or "".
func (d *HeroPictureDef) problem() string {
	if !heroPictureFile.MatchString(d.File) {
		return fmt.Sprintf("file must be pictures/<name>.webp using lower-case letters, digits and -, not %q", d.File)
	}
	if d.Small != "" && !heroPictureFile.MatchString(d.Small) {
		return fmt.Sprintf("small must be pictures/<name>.webp using lower-case letters, digits and -, not %q", d.Small)
	}
	return ""
}

// sanitizeHeroPictures drops what can't be used from hero_pictures, with a
// warning for each, so a bad picture never refuses the system: those heroes
// keep the page's own figure.
func (m *SystemManifest) sanitizeHeroPictures() {
	d := m.HeroPictures
	if d == nil {
		return
	}
	warn := func(reason string) {
		m.HeroPictureWarnings = append(m.HeroPictureWarnings, "hero_pictures: "+reason)
		slog.Warn("system manifest: hero picture dropped", slog.String("system", m.ID), slog.String("reason", reason))
	}
	if !slugPattern.MatchString(d.Field) {
		warn(fmt.Sprintf("field %q is not a field key", d.Field))
		m.HeroPictures = nil
		return
	}
	if len(d.Pictures) > maxHeroPictures {
		warn(fmt.Sprintf("more than %d pictures", maxHeroPictures))
		m.HeroPictures = nil
		return
	}
	keep := func(name string, p HeroPictureDef) (HeroPictureDef, bool) {
		if reason := p.problem(); reason != "" {
			warn(name + ": " + reason)
			return p, false
		}
		if !p.Motion.usable() {
			warn(name + ": motion is not usable, so the picture stays still")
			p.Motion = nil
		}
		return p, true
	}
	pics := make(map[string]HeroPictureDef, len(d.Pictures))
	for name, p := range d.Pictures {
		key := heroPictureKey(name)
		if got, ok := keep(name, p); ok && key != "" {
			pics[key] = got
		}
	}
	d.Pictures = pics
	if d.None != nil {
		got, ok := keep("none", *d.None)
		d.None = &got
		if !ok {
			d.None = nil
		}
	}
}

func heroPictureKey(v string) string { return strings.ToLower(strings.TrimSpace(v)) }

// For is the picture for a hero whose field holds value, or nil.
func (d *HeroPicturesDef) For(value string) *HeroPictureDef {
	if d == nil {
		return nil
	}
	key := heroPictureKey(value)
	if key == "" {
		return d.None
	}
	if p, ok := d.Pictures[key]; ok {
		return &p
	}
	return nil
}

// HeroPicture is a picture as a page uses it: the addresses that serve it and
// its movement.
type HeroPicture struct {
	URL    string         `json:"url"`
	Small  string         `json:"small"`
	Motion *HeroMotionDef `json:"motion,omitempty"`
}

// HeroPictureFor is the picture of campaign's system for a hero whose field
// holds value, or nil. The version in the address lets a browser keep a
// picture until the package changes. Nil for a campaign's own custom system,
// which serves no files (HeroPictureAPI).
func (m *SystemManifest) HeroPictureFor(campaignID, value string) *HeroPicture {
	if m == nil || Dir(m.ID) == "" {
		return nil
	}
	p := m.HeroPictures.For(value)
	if p == nil {
		return nil
	}
	at := func(file string) string {
		return "/campaigns/" + campaignID + "/systems/" + m.ID + "/hero-pictures/" + path.Base(file) + "?v=" + heroPictureVersion(m.Version)
	}
	out := &HeroPicture{URL: at(p.File), Small: at(p.File), Motion: p.Motion}
	if p.Small != "" {
		out.Small = at(p.Small)
	}
	return out
}

// heroPictureVersion keeps only what is plain in an address.
func heroPictureVersion(v string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '.' || r == '-' {
			return r
		}
		return -1
	}, v)
}

// heroPictureData reads the picture called name from sysDir, but only when
// the manifest declares it. Anything else is os.ErrNotExist, whatever is on
// disk. Opening through the folder's root keeps a linked file or folder from
// leading out of the package.
func heroPictureData(sysDir string, d *HeroPicturesDef, name string) ([]byte, error) {
	if sysDir == "" || d == nil || !heroPictureName.MatchString(name) || !d.declares("pictures/"+name) {
		return nil, os.ErrNotExist
	}
	rel := filepath.Join("pictures", name)
	if info, err := os.Lstat(filepath.Join(sysDir, rel)); err != nil || !info.Mode().IsRegular() {
		return nil, os.ErrNotExist
	}
	f, err := os.OpenInRoot(sysDir, rel)
	if err != nil {
		return nil, os.ErrNotExist
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxHeroPictureBytes+1))
	if err != nil || len(data) > maxHeroPictureBytes {
		return nil, os.ErrNotExist
	}
	// The bytes are checked too, so a mislabelled file is never served as a
	// picture.
	if http.DetectContentType(data) != "image/webp" {
		return nil, os.ErrNotExist
	}
	return data, nil
}

func (d *HeroPicturesDef) declares(file string) bool {
	if d.None != nil && (d.None.File == file || d.None.Small == file) {
		return true
	}
	for _, p := range d.Pictures {
		if p.File == file || p.Small == file {
			return true
		}
	}
	return false
}

// HeroPictureAPI serves one declared hero picture. It is package art, the same
// for every reader, and says nothing about the campaign. Only installed
// packages serve them: a campaign's own custom system is data only.
//
// GET /campaigns/:id/systems/:mod/hero-pictures/:name
func (h *SystemHandler) HeroPictureAPI(c *echo.Context) error {
	mod := h.resolveSystem(c)
	if mod == nil {
		return apperror.NewNotFound("system not found")
	}
	m := mod.Info()
	data, err := heroPictureData(Dir(m.ID), m.HeroPictures, c.Param("name"))
	if err != nil {
		return apperror.NewNotFound("this system has no such picture")
	}
	hdr := c.Response().Header()
	hdr.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Cache-Control", "private, max-age=86400")
	return c.Blob(http.StatusOK, "image/webp", data)
}
