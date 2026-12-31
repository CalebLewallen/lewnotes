package main

import (
	"flag"
	"fmt"
)

func runTokenList(a *app, args []string) int {
	rest, err := parseCommandFlags(flag.NewFlagSet("token list", flag.ContinueOnError), args)
	if err != nil {
		return a.out.fail(err)
	}
	if len(rest) != 0 {
		return a.out.fail(&usageError{message: "token list takes no positional arguments"})
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	result, err := a.c.ListTokens(ctx)
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(result, func() {
		for _, token := range result.Tokens {
			fmt.Fprintf(a.out.out, "%s\t%s\t%s\t%s\n", token.ID, token.Name, token.Prefix, token.Scope)
		}
	})
}

func runTokenCreate(a *app, args []string) int {
	rest, err := parseCommandFlags(flag.NewFlagSet("token create", flag.ContinueOnError), args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 1, "name"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 1 {
		return a.out.fail(&usageError{message: "token create accepts one name; quote it if it contains spaces"})
	}
	name := rest[0]
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	issued, err := a.c.CreateToken(ctx, name)
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(issued, func() {
		fmt.Fprintf(a.out.out, "Created token %q (%s)\n", issued.Name, issued.ID)
		fmt.Fprintln(a.out.out, issued.Token)
		fmt.Fprintln(a.out.out, "This token is shown once; store it now.")
	})
}

func runTokenRevoke(a *app, args []string) int {
	rest, err := parseCommandFlags(flag.NewFlagSet("token revoke", flag.ContinueOnError), args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 1, "id"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 1 {
		return a.out.fail(&usageError{message: "token revoke takes one token id"})
	}
	id := rest[0]
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	if err := a.c.RevokeToken(ctx, id); err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(map[string]any{"revoked": true, "id": id}, func() {
		fmt.Fprintf(a.out.out, "Revoked token %s\n", id)
	})
}
