package stack

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
)

// pullableServices names the containers of specs whose image comes from a
// registry, which excludes the ones devstack builds locally.
func pullableServices(specs []config.Resolved) (names []string) {
	for _, sp := range specs {
		for _, c := range sp.Containers() {
			if c.Build == nil {
				names = append(names, c.Name)
			}
		}
	}
	return names
}

// buildImages builds each locally built image of specs that is not on this
// machine yet, once per image. Images already there, from any project, are
// reused. A failure names the service and stops before anything starts.
func (s Stack) buildImages(ctx context.Context, specs []config.Resolved, progress io.Writer) error {
	done := map[string]bool{}
	for _, sp := range specs {
		for _, c := range sp.Containers() {
			if c.Build == nil {
				continue
			}
			version := imageVersion(c, sp, specs)
			ref := c.Ref(version)
			if done[ref] {
				continue
			}
			done[ref] = true
			if s.run(ctx, "", nil, io.Discard, io.Discard, "image", "inspect", ref) == nil {
				continue
			}
			fmt.Fprintf(progress, "  %s: building image %s\n", sp.Service.Name, ref)
			began := time.Now()
			dockerfile := "FROM " + c.Build.From + ":" + version + c.TagSuffix + "\n" + strings.Join(c.Build.Steps, "\n") + "\n"
			var out bytes.Buffer
			if err := s.run(ctx, "", strings.NewReader(dockerfile), &out, &out, "build", "--tag", ref, "-"); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return fmt.Errorf("%s: cannot build image %s: %w: %s", sp.Service.Name, ref, err, lastLine(out.String(), err))
			}
			fmt.Fprintf(progress, "  %s: image %s built (%s)\n", sp.Service.Name, ref, time.Since(began).Round(time.Second))
		}
	}
	return nil
}
