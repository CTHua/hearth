package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/CTHua/hearth/internal/backend"
)

// Only explicitly registered methods are callable over the wire.
var methods = map[string]any{
	"AddCatalogSkill":     (*backend.Backend).AddCatalogSkill,
	"AddMCP":              (*backend.Backend).AddMCP,
	"AddRepo":             (*backend.Backend).AddRepo,
	"AddSkill":            (*backend.Backend).AddSkill,
	"CancelJob":           (*backend.Backend).CancelJob,
	"DescribeRepo":        (*backend.Backend).DescribeRepo,
	"JobState":            (*backend.Backend).JobState,
	"ListFolders":         (*backend.Backend).ListFolders,
	"OpenFolder":          (*backend.Backend).OpenFolder,
	"PinProjectSkill":     (*backend.Backend).PinProjectSkill,
	"PreviewSyncHome":     (*backend.Backend).PreviewSyncHome,
	"PreviewSyncProject":  (*backend.Backend).PreviewSyncProject,
	"PrunePreview":        (*backend.Backend).PrunePreview,
	"ReadFolder":          (*backend.Backend).ReadFolder,
	"ReadMachine":         (*backend.Backend).ReadMachine,
	"RemoveCatalogSkill":  (*backend.Backend).RemoveCatalogSkill,
	"RemoveMCP":           (*backend.Backend).RemoveMCP,
	"RemoveProject":       (*backend.Backend).RemoveProject,
	"RemoveRecent":        (*backend.Backend).RemoveRecent,
	"RemoveRepo":          (*backend.Backend).RemoveRepo,
	"RemoveSkill":         (*backend.Backend).RemoveSkill,
	"SetAgent":            (*backend.Backend).SetAgent,
	"SetMCP":              (*backend.Backend).SetMCP,
	"SetProjectSkills":    (*backend.Backend).SetProjectSkills,
	"SetProtocol":         (*backend.Backend).SetProtocol,
	"SetRepoChoice":       (*backend.Backend).SetRepoChoice,
	"SetRepoChoices":      (*backend.Backend).SetRepoChoices,
	"SetSkills":           (*backend.Backend).SetSkills,
	"SetSubagent":         (*backend.Backend).SetSubagent,
	"StartClone":          (*backend.Backend).StartClone,
	"StartDetectProtocol": (*backend.Backend).StartDetectProtocol,
	"StartFixRemote":      (*backend.Backend).StartFixRemote,
	"StartPrune":          (*backend.Backend).StartPrune,
	"StartSyncAll":        (*backend.Backend).StartSyncAll,
	"StartSyncHome":       (*backend.Backend).StartSyncHome,
	"StartSyncProject":    (*backend.Backend).StartSyncProject,
	"UnpinProjectSkill":   (*backend.Backend).UnpinProjectSkill,
	"UpdateCatalogSkill":  (*backend.Backend).UpdateCatalogSkill,
	"UpdateSkill":         (*backend.Backend).UpdateSkill,
	"Upgrade":             (*backend.Backend).Upgrade,
}

func Methods() []string {
	return slices.Sorted(maps.Keys(methods))
}

func invoke(ctx context.Context, b *backend.Backend, req request) (any, error) {
	fn, ok := methods[req.Method]
	if !ok {
		return nil, fmt.Errorf("unknown method %q", req.Method)
	}
	var params []json.RawMessage
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil || params == nil {
			return nil, fmt.Errorf("%s: expected an array of parameters", req.Method)
		}
	}
	method := reflect.ValueOf(fn)
	sig := method.Type()
	args := []reflect.Value{reflect.ValueOf(b)}
	if sig.NumIn() > 1 && sig.In(1) == reflect.TypeFor[context.Context]() {
		args = append(args, reflect.ValueOf(ctx))
	}
	if want := sig.NumIn() - len(args); len(params) != want {
		return nil, fmt.Errorf("%s: expected %d parameters", req.Method, want)
	}
	for i, raw := range params {
		arg := reflect.New(sig.In(len(args)))
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(arg.Interface()); err != nil ||
			(arg.Elem().Kind() != reflect.Slice && string(raw) == "null") {
			return nil, fmt.Errorf("%s: invalid parameter %d", req.Method, i+1)
		}
		args = append(args, arg.Elem())
	}
	return method.Call(args)[0].Interface(), nil
}
