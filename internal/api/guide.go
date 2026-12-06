package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/spf13/cobra"

	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/guide"
	"github.com/boivie/koll/internal/version"
)

// GuidePath is where the guide is served; one topic is under it.
const GuidePath = Prefix + "/guide"

// newGuide renders the guide for this server: its versions, where to get a
// matching CLI, and the commands of the binary it runs in.
func newGuide(commands *cobra.Command, publicURL string) *guide.Guide {
	g, err := guide.New(guide.Options{
		Root:             commands,
		ServerVersion:    version.Version,
		MinClientVersion: version.MinClientVersion,
		InstallLine:      installLine(),
		PublicURL:        publicURL,
	})
	if err != nil {
		panic(fmt.Sprintf("guide: %v", err))
	}
	return g
}

type guideOutput struct {
	ContentType string `header:"Content-Type"`
	Body        []byte
}

func markdown(s string) *guideOutput {
	return &guideOutput{ContentType: "text/markdown; charset=utf-8", Body: []byte(s)}
}

// registerGuide serves the guide without signing in: it holds nothing but
// how to use Koll, and an agent whose token is wrong needs it most.
func (s *server) registerGuide(a huma.API, g *guide.Guide) {
	huma.Register(a, public(huma.Operation{
		OperationID: "get-guide", Method: http.MethodGet, Path: GuidePath,
		Summary: "The guide to working with Koll, as markdown (koll --help)",
		Tags:    []string{"meta"}, Security: []map[string][]string{},
	}), func(context.Context, *struct{}) (*guideOutput, error) {
		return markdown(g.Overview()), nil
	})

	huma.Register(a, public(huma.Operation{
		OperationID: "get-guide-topic", Method: http.MethodGet, Path: GuidePath + "/{topic}",
		Summary: "One topic of the guide, as markdown (koll help <topic>)",
		Tags:    []string{"meta"}, Security: []map[string][]string{},
	}), func(_ context.Context, in *struct {
		Topic string `path:"topic"`
	}) (*guideOutput, error) {
		text, ok := g.Topic(in.Topic)
		if !ok {
			return nil, s.fail(domain.Errorf(domain.CodeNotFound, "no guide topic %q; the topics are %s (or all)",
				in.Topic, strings.Join(guide.Names(), ", ")))
		}
		return markdown(text), nil
	})
}
