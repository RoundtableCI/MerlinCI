// Command merlin-mcp is MerlinCI's MCP server: it lets Claude, or any other
// MCP client, operate a running MerlinCI through merlin-api. It runs on the
// person's own machine, speaks MCP over standard input and output, and holds
// no state. Every rule MerlinCI enforces is still enforced by merlin-api.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/RoundtableCI/MerlinCI/internal/app"
)

func main() {
	// Standard output carries the protocol, so errors go to standard error.
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "merlin-mcp:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	env, err := app.LoadEnv()
	if err != nil {
		return err
	}
	c, err := newClient(env.APIURL, env.APIToken)
	if err != nil {
		return err
	}
	return newServer(c).Run(ctx, &mcp.StdioTransport{})
}
