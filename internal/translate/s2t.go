package translate

import (
	"sync"

	"github.com/ApesPlan/OpenCC-go"
)

var (
	s2tOnce sync.Once
	s2tCC   *opencc.OpenCC
	s2tErr  error
)

// SimplifiedToTraditional converts Simplified Chinese text to Traditional
// Chinese using OpenCC (s2t conversion table). Returns the input unchanged
// if the conversion engine fails to initialize.
func SimplifiedToTraditional(s string) string {
	if s == "" {
		return s
	}
	s2tOnce.Do(func() {
		s2tCC, s2tErr = opencc.New("s2t")
	})
	if s2tCC == nil {
		return s
	}
	out, err := s2tCC.Convert(s)
	if err != nil {
		return s
	}
	return out
}
