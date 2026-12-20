package cli

import (
	"context"
	"strings"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/rpc"
)

const guiServer = "gui-server"

// IsGUIServer lets main set signal handling only for the stdio server.
func IsGUIServer(args []string) bool {
	_, rest, help, err := globalFlags(args)
	return err == nil && !help && len(rest) > 0 && rest[0] == guiServer
}

func runGUIServer(ctx context.Context, s streams, _ globals, args []string) error {
	fs := newFlagSet(guiServer)
	var nonces listFlag
	fs.Var(&nonces, "nonce", "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || len(nonces) != 1 ||
		nonces[0] == "" ||
		strings.Trim(nonces[0], "0123456789abcdefABCDEF") != "" {
		return apperr.New(apperr.Usage, "%s", brand.GUIServerUsage)
	}
	b, err := backend.New("")
	if err != nil {
		return err
	}
	return rpc.Serve(ctx, b, s.in, s.out, nonces[0])
}
