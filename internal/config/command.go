package config

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Command is a lifecycle command in any of the three devcontainer forms:
// a shell string, an argv array, or an object of named commands that run in
// parallel.
type Command struct {
	Shell    string
	Args     []string
	Parallel []NamedCommand
}

// NamedCommand is one entry of an object-form lifecycle command.
type NamedCommand struct {
	Name    string
	Command Command
}

// IsEmpty reports whether the command has nothing to run.
func (c Command) IsEmpty() bool {
	return c.Shell == "" && len(c.Args) == 0 && len(c.Parallel) == 0
}

// UnmarshalJSON accepts a string, an array of strings, or an object whose
// values are strings or arrays of strings.
func (c *Command) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*c = Command{Shell: s}
		return nil
	}
	var args []string
	if err := json.Unmarshal(data, &args); err == nil {
		*c = Command{Args: args}
		return nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return fmt.Errorf("lifecycle command must be a string, array or object")
	}
	keys, err := orderedKeys(data)
	if err != nil {
		return err
	}
	out := Command{}
	for _, k := range keys {
		var sub Command
		if err := sub.UnmarshalJSON(obj[k]); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		if len(sub.Parallel) > 0 {
			return fmt.Errorf("%s: nested objects are not allowed", k)
		}
		out.Parallel = append(out.Parallel, NamedCommand{Name: k, Command: sub})
	}
	*c = out
	return nil
}

// MarshalJSON writes the form UnmarshalJSON read.
func (c Command) MarshalJSON() ([]byte, error) {
	if len(c.Parallel) == 0 {
		if c.Args != nil {
			return json.Marshal(c.Args)
		}
		return json.Marshal(c.Shell)
	}
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, p := range c.Parallel {
		if i > 0 {
			buf.WriteByte(',')
		}
		k, err := json.Marshal(p.Name)
		if err != nil {
			return nil, err
		}
		v, err := json.Marshal(p.Command)
		if err != nil {
			return nil, err
		}
		buf.Write(k)
		buf.WriteByte(':')
		buf.Write(v)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// Map applies fn to every string in the command.
func (c Command) Map(fn func(string) string) Command {
	out := Command{}
	if c.Shell != "" {
		out.Shell = fn(c.Shell)
	}
	for _, a := range c.Args {
		out.Args = append(out.Args, fn(a))
	}
	for _, p := range c.Parallel {
		out.Parallel = append(out.Parallel, NamedCommand{Name: p.Name, Command: p.Command.Map(fn)})
	}
	return out
}
