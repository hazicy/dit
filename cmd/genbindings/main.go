// Command genbindings derives the native runtime clients from bridge.Methods.
package main

import (
	"dit/internal/bridge"
	"dit/internal/routing"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
)

type lang int

const (
	cs lang = iota
	kt
	swift
)

func (l lang) selectType(c, k, s string) string { return []string{c, k, s}[l] }
func (l lang) typ(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Pointer:
		return l.typ(t.Elem())
	case reflect.String:
		return l.selectType("string", "String", "String")
	case reflect.Bool:
		return l.selectType("bool", "Boolean", "Bool")
	case reflect.Uint16, reflect.Int:
		return l.selectType("int", "Int", "Int")
	case reflect.Int64:
		return l.selectType("long", "Long", "Int64")
	case reflect.Uint64:
		return l.selectType("ulong", "Long", "UInt64")
	case reflect.Struct:
		return "Rt" + t.Name()
	case reflect.Slice:
		e := l.typ(t.Elem())
		return l.selectType(e+"[]", "List<"+e+">", "["+e+"]")
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			panic("non-string map key")
		}
		e := l.typ(t.Elem())
		return l.selectType("Dictionary<string, "+e+">", "Map<String, "+e+">", "[String: "+e+"]")
	}
	panic(t.String())
}
func member(s string) string {
	switch s {
	case "DNSMode":
		return "dnsMode"
	case "IPv6":
		return "ipv6"
	case "Override":
		return "overrideDest"
	case "Protocol":
		return "protocolName"
	}
	if s == strings.ToUpper(s) {
		return strings.ToLower(s)
	}
	return strings.ToLower(s[:1]) + s[1:]
}
func (l lang) fieldType(f reflect.StructField) (string, bool) {
	n := l.typ(f.Type)
	nullable := f.Type.Kind() == reflect.Pointer || strings.Contains(f.Tag.Get("json"), "omitempty")
	if nullable {
		n += "?"
	}
	return n, nullable
}
func kotlinRead(t reflect.Type, v string) string {
	switch t.Kind() {
	case reflect.Pointer:
		return kotlinRead(t.Elem(), v)
	case reflect.Struct:
		return "Rt" + t.Name() + ".decode(" + v + " as JSONObject)"
	case reflect.Int, reflect.Uint16:
		return "(" + v + " as Number).toInt()"
	case reflect.Int64, reflect.Uint64:
		return "(" + v + " as Number).toLong()"
	case reflect.String:
		return v + " as String"
	case reflect.Bool:
		return v + " as Boolean"
	case reflect.Slice:
		return "(" + v + " as JSONArray).let { arr -> List(arr.length()) { i -> " + kotlinRead(t.Elem(), "arr.get(i)") + " } }"
	case reflect.Map:
		return "(" + v + " as JSONObject).let { obj -> obj.keys().asSequence().associateWith { k -> " + kotlinRead(t.Elem(), "obj.get(k)") + " } }"
	}
	panic(t.String())
}
func kotlinWrite(t reflect.Type, v string) string {
	switch t.Kind() {
	case reflect.Pointer:
		return kotlinWrite(t.Elem(), v)
	case reflect.Struct:
		return v + ".json()"
	case reflect.String, reflect.Bool, reflect.Int, reflect.Uint16, reflect.Int64, reflect.Uint64:
		return v
	case reflect.Slice:
		elem := t.Elem()
		if elem.Kind() == reflect.String || elem.Kind() == reflect.Bool || elem.Kind() == reflect.Int || elem.Kind() == reflect.Int64 {
			return "JSONArray(" + v + ")"
		}
		return "JSONArray(" + v + ".map { " + kotlinWrite(elem, "it") + " })"
	case reflect.Map:
		return "JSONObject().apply { " + v + ".forEach { (k, item) -> put(k, " + kotlinWrite(t.Elem(), "item") + ") } }"
	}
	panic(t.String())
}
func (l lang) structure(t reflect.Type, input bool) string {
	var fields, keys, args, encode []string
	n := l.typ(t)
	for _, f := range reflect.VisibleFields(t) {
		if f.Anonymous {
			continue
		}
		wire, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if wire == "" {
			wire = f.Name
		}
		prop := member(f.Name)
		typ, optional := l.fieldType(f)
		switch l {
		case cs:
			v := fmt.Sprintf("[property: JsonPropertyName(%q)] %s %s", wire, typ, f.Name)
			if optional && input {
				v += " = null"
			}
			fields = append(fields, v)
		case kt:
			v := "val " + prop + ": " + typ
			if optional && input {
				v += " = null"
			}
			fields = append(fields, v)
			read := kotlinRead(f.Type, "o.get("+fmt.Sprintf("%q", wire)+")")
			if optional {
				read = fmt.Sprintf("if (o.isNull(%q)) null else %s", wire, read)
			}
			args = append(args, prop+" = "+read)
			expr := kotlinWrite(f.Type, prop)
			put := fmt.Sprintf("put(%q, %s)", wire, expr)
			if optional {
				put = "if (" + prop + " != null) " + put
			}
			encode = append(encode, put)
		case swift:
			v := "let " + prop + ": " + typ
			if optional && input {
				v = "var " + prop + ": " + typ + " = nil"
			}
			fields = append(fields, v)
			keys = append(keys, fmt.Sprintf("case %s = %q", prop, wire))
		}
	}
	switch l {
	case cs:
		return "internal sealed record " + n + "(\n    " + strings.Join(fields, ",\n    ") + ");\n"
	case kt:
		body := "    companion object {\n        fun decode(o: JSONObject) = " + n + "(\n            " + strings.Join(args, ",\n            ") + "\n        )\n    }"
		if input {
			body = "    fun json() = JSONObject().apply {\n        " + strings.Join(encode, "\n        ") + "\n    }"
		}
		return "internal data class " + n + "(\n    " + strings.Join(fields, ",\n    ") + "\n) {\n" + body + "\n}\n"
	default:
		return "struct " + n + ": Codable, Sendable {\n    " + strings.Join(fields, "\n    ") + "\n    enum CodingKeys: String, CodingKey {\n        " + strings.Join(keys, "\n        ") + "\n    }\n}\n"
	}
}
func (l lang) method(m bridge.Method) string {
	out := l.typ(m.Output)
	arg, params := "", ""
	if m.Input.Name() != "empty" {
		arg = l.selectType(l.typ(m.Input)+" value", "value: "+l.typ(m.Input), "_ value: "+l.typ(m.Input))
		params = ", value"
		if l == kt && m.Input.Kind() == reflect.Struct {
			params += ".json()"
		}
	}
	switch l {
	case cs:
		return fmt.Sprintf("    internal static Task<%s> %s(%s) => DitCore.Call<%s>(%q%s);", out, m.Name, arg, out, m.Name, params)
	case kt:
		return fmt.Sprintf("    fun %s(%s): %s = %s", member(m.Name), arg, out, kotlinRead(m.Output, fmt.Sprintf("Core.call(%q%s)", m.Name, params)))
	default:
		return fmt.Sprintf("    func api%s(%s) async throws -> %s { try await runtimeCall(%q%s) }", m.Name, arg, out, m.Name, params)
	}
}
func generate(l lang) string {
	models := map[string]reflect.Type{}
	inputs := map[reflect.Type]bool{}
	var visit func(reflect.Type)
	visit = func(t reflect.Type) {
		switch t.Kind() {
		case reflect.Slice, reflect.Map, reflect.Pointer:
			visit(t.Elem())
		case reflect.Struct:
			if t.Name() == "empty" {
				return
			}
			if old, ok := models[t.Name()]; ok {
				if old != t {
					panic("name conflict")
				}
				return
			}
			models[t.Name()] = t
			for _, f := range reflect.VisibleFields(t) {
				if !f.Anonymous {
					visit(f.Type)
				}
			}
		}
	}
	var methods, names []string
	for _, m := range bridge.Methods {
		visit(m.Input)
		visit(m.Output)
		inputs[m.Input] = true
		methods = append(methods, l.method(m))
	}
	for k := range models {
		names = append(names, k)
	}
	slices.Sort(names)
	var b strings.Builder
	b.WriteString("// Generated by go generate ./internal/bridge. Do not edit.\n")
	b.WriteString(l.selectType("#nullable enable\nusing System.Collections.Generic;\nusing System.Text.Json.Serialization;\nusing System.Threading.Tasks;\nnamespace Dit.Services;\n", "package app.dit.client.store\n\nimport org.json.JSONArray\nimport org.json.JSONObject\n", "import Foundation\n"))
	if l != kt {
		loopback, _ := json.Marshal(routing.LoopbackExceptions())
		lan, _ := json.Marshal(routing.LANExceptions())
		if l == swift {
			fmt.Fprintf(&b, "\nenum ProxyExceptions {\n    static let loopback = %s\n    static let lan = %s\n}\n", loopback, lan)
		} else {
			fmt.Fprintf(&b, "\ninternal static class ProxyExceptions\n{\n    internal static string[] Loopback => %s;\n    internal static string[] Lan => %s;\n}\n", loopback, lan)
		}
	}
	for _, k := range names {
		t := models[k]
		b.WriteString("\n" + l.structure(t, inputs[t]))
	}
	b.WriteString(l.selectType("\ninternal static class RuntimeApi\n{\n", "\ninternal object RuntimeApi {\n", "\nextension CoreStore {\n"))
	b.WriteString(strings.Join(methods, "\n") + "\n}\n")
	return b.String()
}

var targets = []string{"../../apps/windows/Services/RuntimeApi.g.cs", "../../apps/android/app/src/main/java/app/dit/client/store/RuntimeApi.g.kt", "../../apps/apple/Shared/Store/RuntimeApi.g.swift"}

func main() {
	for l, path := range targets {
		if err := os.WriteFile(path, []byte(generate(lang(l))), 0644); err != nil {
			panic(err)
		}
	}
}
