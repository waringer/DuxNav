package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// SchemaDir is the folder of the JSON schemas below the configuration
// directory; DuxNav writes them there so that editors can check and
// complete its files ("$schema", see SchemaRef).
const SchemaDir = "schemas"

// SchemaDraft is the JSON Schema version the schemas are written in; it
// is the one editors support best.
const SchemaDraft = "http://json-schema.org/draft-07/schema#"

// Schema is a JSON schema, as far as DuxNav's files need it.
// EnumDescriptions and MarkdownDescription are extensions of VS Code;
// other editors ignore them.
type Schema struct {
	Draft                string             `json:"$schema,omitempty"`
	ID                   string             `json:"$id,omitempty"`
	Title                string             `json:"title,omitempty"`
	Description          string             `json:"description,omitempty"`
	MarkdownDescription  string             `json:"markdownDescription,omitempty"`
	Type                 any                `json:"type,omitempty"` // a name or a list of names
	Enum                 []any              `json:"enum,omitempty"`
	EnumDescriptions     []string           `json:"enumDescriptions,omitempty"`
	Const                any                `json:"const,omitempty"`
	Minimum              *float64           `json:"minimum,omitempty"`
	Maximum              *float64           `json:"maximum,omitempty"`
	Pattern              string             `json:"pattern,omitempty"`
	Examples             []any              `json:"examples,omitempty"`
	Default              any                `json:"default,omitempty"`
	Properties           map[string]*Schema `json:"properties,omitempty"`
	PatternProperties    map[string]*Schema `json:"patternProperties,omitempty"`
	AdditionalProperties any                `json:"additionalProperties,omitempty"` // false (Closed) or a *Schema
	PropertyNames        *Schema            `json:"propertyNames,omitempty"`
	Required             []string           `json:"required,omitempty"`
	Items                *Schema            `json:"items,omitempty"`
	MinItems             *int               `json:"minItems,omitempty"`
	MaxItems             *int               `json:"maxItems,omitempty"`
	OneOf                []*Schema          `json:"oneOf,omitempty"`
	AnyOf                []*Schema          `json:"anyOf,omitempty"`
	AllOf                []*Schema          `json:"allOf,omitempty"`
	Not                  *Schema            `json:"not,omitempty"`
	If                   *Schema            `json:"if,omitempty"`
	Then                 *Schema            `json:"then,omitempty"`
	Else                 *Schema            `json:"else,omitempty"`
	Ref                  string             `json:"$ref,omitempty"`
	Definitions          map[string]*Schema `json:"definitions,omitempty"`
}

// Closed returns s with additionalProperties false: fields it does not
// name are errors (typing errors in a name).
func (s *Schema) Closed() *Schema {
	s.AdditionalProperties = false
	return s
}

// SchemaFile returns the name of the schema of the configuration file
// name, such as "settings.schema.json" for "settings.json".
func SchemaFile(name string) string {
	return strings.TrimSuffix(name, ".json") + ".schema.json"
}

// SchemaRef returns the "$schema" of the configuration file name: the
// path of its schema relative to the file.
func SchemaRef(name string) string {
	return "./" + SchemaDir + "/" + SchemaFile(name)
}

// WriteSchema writes the schema of the configuration file name into
// SchemaDir, atomically; a file with the same content is left as it is.
func WriteSchema(name string, schema any) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(schema, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return WriteIfChanged(filepath.Join(dir, SchemaDir, SchemaFile(name)), data)
}

// WriteIfChanged writes the file path, atomically and with its folder; one
// with the same content is left as it is.
func WriteIfChanged(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, werr := f.Write(data)
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
