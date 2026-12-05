package quantity

import (
	_ "embed"
	"errors"
	"net/http"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/quantity/gen"
)

//go:embed gear.yaml
var Manifest []byte

type Gear struct{}

var _ gen.Handler = (*Gear)(nil)

func New() *Gear { return &Gear{} }

var ErrNoOperations = errors.New("contract/openapi.yaml has no operations yet")

func Handler(g *Gear) (http.Handler, error) {
	srv, err := gen.NewServer(g,
		gen.WithErrorHandler(gearkit.ErrorHandler),
		gen.WithNotFound(gearkit.NotFound),
		gen.WithMethodNotAllowed(gearkit.MethodNotAllowed),
	)
	if err != nil {
		return nil, err
	}
	// ogen v1.27.0 generates no router, so no ServeHTTP, for a contract without operations.
	h, ok := any(srv).(http.Handler)
	if !ok {
		return nil, ErrNoOperations
	}
	return h, nil
}
