package security

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/big"
	mathrand "math/rand"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

const captchaTTL = 2 * time.Minute
const captchaCapacity = 2048
const captchaAlphabet = "23456789"

type captchaScope struct{ identity, ip string }
type captchaEntry struct {
	scope   captchaScope
	digest  [32]byte
	expires time.Time
}
type captchaStore struct {
	sync.Mutex
	items map[string]captchaEntry
}
type loginCaptcha struct {
	Required  bool   `json:"required"`
	ID        string `json:"id,omitempty"`
	Image     string `json:"image,omitempty"`
	ExpiresIn int    `json:"expiresIn,omitempty"`
}

func (s *captchaStore) issue(scope captchaScope, now time.Time) (*loginCaptcha, error) {
	s.Lock()
	defer s.Unlock()
	if s.items == nil {
		s.items = make(map[string]captchaEntry)
	}
	for id, entry := range s.items {
		if !entry.expires.After(now) || entry.scope == scope {
			delete(s.items, id)
		}
	}
	if len(s.items) >= captchaCapacity {
		return nil, fmt.Errorf("验证码服务繁忙，请稍后再试")
	}
	code := make([]byte, 6)
	for i := range code {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(captchaAlphabet))))
		if err != nil {
			return nil, err
		}
		code[i] = captchaAlphabet[n.Int64()]
	}
	var nonce [32]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	picture, err := renderCaptcha(string(code))
	if err != nil {
		return nil, err
	}
	id := base64.RawURLEncoding.EncodeToString(nonce[:])
	s.items[id] = captchaEntry{scope: scope, digest: sha256.Sum256(code), expires: now.Add(captchaTTL)}
	return &loginCaptcha{Required: true, ID: id, Image: "data:image/png;base64," + base64.StdEncoding.EncodeToString(picture), ExpiresIn: int(captchaTTL / time.Second)}, nil
}

// consume 在锁内取出并删除挑战，错误答案和重复请求都不能再次使用。
func (s *captchaStore) consume(scope captchaScope, id, answer string, now time.Time) bool {
	s.Lock()
	entry, ok := s.items[id]
	delete(s.items, id)
	s.Unlock()
	if !ok || entry.scope != scope || !entry.expires.After(now) || len(answer) > 16 {
		return false
	}
	digest := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(answer))))
	return subtle.ConstantTimeCompare(digest[:], entry.digest[:]) == 1
}

func renderCaptcha(code string) ([]byte, error) {
	var seed [8]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return nil, err
	}
	r := mathrand.New(mathrand.NewSource(int64(binary.LittleEndian.Uint64(seed[:]))))
	img := image.NewRGBA(image.Rect(0, 0, 208, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 208; x++ {
			img.SetRGBA(x, y, color.RGBA{246, 248, 252, 255})
		}
	}
	for i := 0; i < 240; i++ {
		img.SetRGBA(r.Intn(208), r.Intn(64), color.RGBA{uint8(150 + r.Intn(70)), uint8(150 + r.Intn(70)), uint8(150 + r.Intn(70)), 255})
	}
	for i, ch := range code {
		mask := image.NewAlpha(image.Rect(0, 0, 7, 13))
		d := font.Drawer{Dst: mask, Src: image.White, Face: basicfont.Face7x13, Dot: fixed.P(0, 11)}
		d.DrawString(string(ch))
		angle := (r.Float64() - .5) * .38
		c, s := math.Cos(angle), math.Sin(angle)
		ox, oy := 10+i*32+r.Intn(3), 10+r.Intn(8)
		ink := color.RGBA{uint8(25 + r.Intn(45)), uint8(35 + r.Intn(50)), uint8(65 + r.Intn(55)), 255}
		for y := -4; y < 43; y++ {
			for x := -5; x < 28; x++ {
				sx := int(math.Floor((c*float64(x-10) + s*float64(y-19) + 10) / 3))
				sy := int(math.Floor((-s*float64(x-10) + c*float64(y-19) + 19) / 3))
				if image.Pt(sx, sy).In(mask.Bounds()) && mask.AlphaAt(sx, sy).A > 0 {
					img.SetRGBA(ox+x, oy+y, ink)
				}
			}
		}
	}
	for i := 0; i < 3; i++ {
		phase := r.Float64() * 6
		for x := 0; x < 208; x++ {
			y := int(30 + float64(i-1)*14 + 6*math.Sin(float64(x)/23+phase))
			img.SetRGBA(x, y, color.RGBA{130, 150, 180, 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
