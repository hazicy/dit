//go:build ignore

// Run with go generate ./internal/kernel/remote.
package main

import (
	"bytes"
	"dit/internal/kernel"
	"fmt"
	"go/format"
	"os"
	"reflect"
	"strings"
)

func main() {
	var b bytes.Buffer
	fmt.Fprint(&b, `// Code generated from kernel.Kernel. DO NOT EDIT.
package remote
import ("dit/internal/kernel";"dit/internal/model";"dit/internal/routing")

// JSON-RPC treats a bare null result as an error. Preserve nil slices and maps.
type Result[T any] struct { Value T }
`)
	iface := reflect.TypeFor[kernel.Kernel]()
	for i := 0; i < iface.NumMethod(); i++ {
		m := iface.Method(i)
		name, t := m.Name, m.Type
		switch name {
		case "Compile", "CompileAll", "InjectRuntime", "Start", "Stop", "Done", "Active", "Configure", "SetLogHandler", "Reload", "Traffic", "SetMixedPort":
			continue
		case "CheckProvider", "ClearDNS", "ClearFakeIP", "CloseAllConnections", "CloseConnection", "Connections",
			"FlushDNS", "FreeMemory", "Groups", "Health", "Inspect", "MatchRule", "Memory", "Providers", "Resolve",
			"Reverse", "Rules", "RuntimeOptions", "SelectProxy", "SetAllowLAN", "SetMode", "SetRule",
			"SetTUN", "TestGroupDelay", "TestProxyDelay", "UnfixProxy", "UpdateGeo", "UpdateProvider", "UpdateProviders":
		default:
			panic("review the service boundary before exposing " + name)
		}
		var args, fields, names, pass []string
		for j := 0; j < t.NumIn(); j++ {
			arg := fmt.Sprintf("arg%d", j)
			field := fmt.Sprintf("Arg%d", j)
			names = append(names, arg)
			args = append(args, arg+" "+t.In(j).String())
			fields = append(fields, field+" "+t.In(j).String())
			pass = append(pass, "in."+field)
		}
		output := "struct{}"
		hasErr := t.Out(t.NumOut()-1) == reflect.TypeFor[error]()
		onlyErr := hasErr && t.NumOut() == 1
		if !onlyErr {
			output = t.Out(0).String()
		}
		result := t.Out(0).String()
		if t.NumOut() == 2 {
			result = "(" + output + ",error)"
		}
		in := "struct{}"
		if len(fields) > 0 {
			in = name + "Args"
			fmt.Fprintf(&b, "type %s struct {%s}\n", in, strings.Join(fields, ";"))
		}
		fmt.Fprintf(&b, "func(c *Client) %s(%s) %s {\n", name, strings.Join(args, ","), result)
		expr := fmt.Sprintf("c.call(%q,%s{%s},", name, in, strings.Join(names, ","))
		switch {
		case onlyErr:
			fmt.Fprintln(&b, "return "+expr+"&struct{}{})}")
		case hasErr:
			fmt.Fprintf(&b, "var out Result[%s]; err:=%s&out);return out.Value,err}\n", output, expr)
		default:
			fmt.Fprintf(&b, "var out Result[%s]; _=%s&out);return out.Value}\n", output, expr)
		}
		if !onlyErr {
			output = "Result[" + output + "]"
		}
		fmt.Fprintf(&b, "func(s *endpoint) %s(in %s,out *%s) error {\n", name, in, output)
		expr = "s.engine." + name + "(" + strings.Join(pass, ",") + ")"
		switch {
		case onlyErr:
			fmt.Fprintln(&b, "return "+expr+"}")
		case hasErr:
			fmt.Fprintln(&b, "var err error; out.Value,err="+expr+";return err}")
		default:
			fmt.Fprintln(&b, "out.Value="+expr+";return nil}")
		}
	}
	source, err := format.Source(b.Bytes())
	if err != nil {
		panic(err)
	}
	if err = os.WriteFile("methods_gen.go", source, 0644); err != nil {
		panic(err)
	}
}
