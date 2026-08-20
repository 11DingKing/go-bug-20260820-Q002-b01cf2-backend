package service

import (
	"crypto/rand"
	"encoding/hex"
	"io"

	"github.com/oklog/ulid/v2"
)

type ULIDGenerator struct{}

func NewULIDGenerator() *ULIDGenerator {
	return &ULIDGenerator{}
}

func (g *ULIDGenerator) NewULID() string {
	return ulid.Make().String()
}

func (g *ULIDGenerator) NewID() string {
	return "ent_" + ulid.Make().String()
}

type IDGen struct {
	entropy io.Reader
}

func NewIDGen() *IDGen {
	return &IDGen{entropy: ulid.DefaultEntropy()}
}

func (g *IDGen) CohortID() string    { return "bat_" + ulid.MustNew(ulid.Now(), g.entropy).String() }
func (g *IDGen) DocID() string       { return "doc_" + ulid.MustNew(ulid.Now(), g.entropy).String() }
func (g *IDGen) OperationID() string { return "tsk_" + ulid.MustNew(ulid.Now(), g.entropy).String() }
func (g *IDGen) QualificationID() string {
	return "ldg_" + ulid.MustNew(ulid.Now(), g.entropy).String()
}
func (g *IDGen) IncidentID() string { return "qur_" + ulid.MustNew(ulid.Now(), g.entropy).String() }
func (g *IDGen) CallbackID() string { return "cbk_" + ulid.MustNew(ulid.Now(), g.entropy).String() }
func (g *IDGen) FailureID() string  { return "flr_" + ulid.MustNew(ulid.Now(), g.entropy).String() }

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
