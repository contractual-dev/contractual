// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/contractual-dev/contractual/internal/adapters/npmconsumer"
	"github.com/contractual-dev/contractual/internal/registry"
)

type RegistryOptions struct {
	Command, Format string
	Operands        []string
	Locked          bool
	From, To        string
}

func lockRequest(cwd, name string) (registry.Request, error) {
	root, err := os.OpenRoot(cwd)
	if err != nil {
		return registry.Request{}, errors.New("cannot open the consumer directory")
	}
	defer root.Close()
	read := func(path string) ([]byte, error) {
		f, err := root.Open(path)
		if err != nil {
			return nil, fmt.Errorf("cannot read %s", path)
		}
		defer f.Close()
		const maxBytes = 16 << 20
		data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
		if err != nil || len(data) > maxBytes {
			return nil, fmt.Errorf("invalid or oversized %s", path)
		}
		return data, nil
	}
	manifest, err := read("package.json")
	if err != nil {
		return registry.Request{}, err
	}
	lock, err := read("package-lock.json")
	if err != nil {
		return registry.Request{}, err
	}
	return registry.Locked(name, manifest, lock)
}

func (r Runtime) registryRead(opts RegistryOptions) (map[string]any, error) {
	if opts.Command == "registry list" {
		if len(opts.Operands) != 0 {
			return nil, errors.New("registry list takes no arguments")
		}
		client, err := npmconsumer.Configured("")
		if err != nil {
			return nil, err
		}
		candidates, supported, err := client.Candidates(context.Background())
		if err != nil {
			return nil, err
		}
		report := map[string]any{"registry": client.Endpoint(), "coverage": "unsupported", "complete": false}
		if supported {
			packages := make([]map[string]any, 0, len(candidates))
			for _, pkg := range candidates {
				c := registry.Inspect(pkg)
				packages = append(packages, map[string]any{"name": pkg.Name, "version": pkg.Version, "type": c.Type, "contract": c.Contract, "entrypoint": c.Entrypoint,
					"prerelease": strings.Contains(pkg.Version, "-"), "source": map[string]any{"repository": c.Source.Repository, "commit": c.Source.Commit, "verified": false}, "history": []string{pkg.Version}, "verified": true})
			}
			report["coverage"], report["packages"] = "partial", packages
		}
		return report, nil
	}
	if len(opts.Operands) != 1 {
		return nil, errors.New("expected one scoped package")
	}
	name := opts.Operands[0]
	request := registry.Request{Name: name}
	if opts.Command == "registry diff" {
		if !registry.Exact(opts.From) || !registry.Exact(opts.To) {
			return nil, errors.New("registry diff requires exact --from and --to versions")
		}
		request.Selector = opts.From
	} else if opts.Locked {
		var err error
		request, err = lockRequest(r.Cwd, name)
		if err != nil {
			return nil, err
		}
	} else {
		pos := strings.LastIndex(name, "@")
		if pos <= 0 || pos == len(name)-1 {
			return nil, errors.New("expected @scope/package@version or --locked")
		}
		request.Name, request.Selector = name[:pos], name[pos+1:]
	}
	if !registry.ValidateName(request.Name) {
		return nil, errors.New("expected a scoped npm package")
	}
	scope, _, _ := strings.Cut(request.Name, "/")
	client, err := npmconsumer.Configured(scope)
	if err != nil {
		return nil, err
	}
	left, err := client.Fetch(context.Background(), request)
	if err != nil {
		return nil, err
	}
	if opts.Command == "registry diff" {
		right, err := client.Fetch(context.Background(), registry.Request{Name: request.Name, Selector: opts.To})
		if err != nil {
			return nil, err
		}
		diff := registry.Compare(left, right)
		if diff.Compatible == nil {
			return nil, fmt.Errorf("cannot compare contracts: %s", diff.Reason)
		}
		return map[string]any{
			"name": request.Name, "from": left.Version, "to": right.Version,
			"compatible": *diff.Compatible, "suggestedBump": diff.SuggestedBump, "findings": diff.Findings,
		}, nil
	}
	c := registry.Inspect(left)
	if c.Status != "verified" {
		return nil, errors.New(c.Problem)
	}
	return map[string]any{
		"name": left.Name, "version": left.Version, "contract": c.Contract, "type": c.Type,
		"entrypoint": c.Entrypoint, "verified": true, "digest": c.Digest,
		"locked": opts.Locked, "prerelease": strings.Contains(strings.SplitN(c.Version, "+", 2)[0], "-"),
		"source": map[string]any{"repository": c.Source.Repository, "commit": c.Source.Commit,
			"path": c.Source.Path, "releaseId": c.Source.ReleaseID, "verified": false},
	}, nil
}

// Registry performs read-only npm operations. Never print raw package data,
// credentials, HTTP responses or native configuration on failure.
func (r Runtime) Registry(opts RegistryOptions) int {
	if opts.Format != "text" && opts.Format != "json" {
		r.Output.Errorln("Error: --format must be text or json")
		return 1
	}
	report, err := r.registryRead(opts)
	if err != nil {
		report = map[string]any{"error": err.Error()}
	}
	report["provider"], report["command"] = "npm", opts.Command
	report["reportVersion"], report["success"] = "1", err == nil
	if opts.Format == "json" {
		if e := json.NewEncoder(r.Output.Out).Encode(report); e != nil {
			r.Output.Errorln("Error: cannot write registry report")
			return 1
		}
	} else if err == nil {
		switch opts.Command {
		case "registry list":
			if packages, ok := report["packages"].([]map[string]any); ok {
				r.Output.Println("Partial npm inventory")
				for _, p := range packages {
					r.Output.Println(p["name"], p["version"], p["type"], p["entrypoint"])
				}
			} else {
				r.Output.Println("Inventory unsupported for generic npm. Inspect a known package instead.")
			}
		case "registry diff":
			r.Output.Println(report["name"], report["from"], "→", report["to"], "suggested bump", report["suggestedBump"])
			for _, f := range report["findings"].([]registry.Finding) {
				r.Output.Println(f.Classification, f.Method, fmt.Sprintf("%q", f.Path), f.Code)
			}
		default:
			r.Output.Println(report["name"], report["version"], report["type"], report["entrypoint"])
			r.Output.Println("Verified artifact. Git provenance is declared only.")
		}
	}
	if err != nil {
		r.Output.Errorln("Error:", err)
		if errors.Is(err, npmconsumer.ErrDenied) || opts.Command == "registry list" {
			return 2
		}
		return 1
	}
	return 0
}
