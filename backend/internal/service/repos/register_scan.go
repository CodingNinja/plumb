package repos

import (
	"context"
	"errors"
	"os"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// ScanContributions are the constructors service.Register takes for repos.scan.
func ScanContributions() []func() kit.Contribution {
	return []func() kit.Contribution{func() kit.Contribution {
		return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodReposScan, Handler: scanOp, Limits: kit.Limits{}}
	}}
}

// scanOp looks inside a folder and says what is there. It reads the folder and the list of watched repositories and
// changes neither.
func scanOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ReposScanParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	var registered []string
	rs, err := allRepos(ctx, call.Runtime)
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		registered = append(registered, r.Record().RootPath)
	}
	res, err := (&scanner{registered: registered}).scan(ctx, p.Path, p.MaxRepos)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || isNotAFolder(err) {
			return nil, &gen.RPCError{
				Code: int64(gen.ErrorCodeInvalidParams), Message: "That folder doesn't exist, or isn't a folder: " + p.Path,
				Data: &gen.ErrorData{PlumbCode: gen.PlumbCodeInvalidParams, MessageKey: "error.repos.add.not_a_folder",
					Details: map[string]string{"path": "path"}},
			}
		}
		return nil, err
	}
	return res, nil
}
