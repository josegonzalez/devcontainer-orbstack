package config

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// KV is a single key/value pair from a JSON object.
type KV struct {
	Key   string
	Value string
}

// OrderedEnv is a JSON object of string values that keeps the order the keys
// were written in, so later entries can refer to earlier ones.
type OrderedEnv []KV

// UnmarshalJSON decodes an object of strings while preserving key order.
func (o *OrderedEnv) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok == nil {
		*o = nil
		return nil
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return fmt.Errorf("expected an object of strings")
	}
	var out OrderedEnv
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := keyTok.(string)
		if !ok {
			return fmt.Errorf("expected a string key")
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return err
		}
		var val string
		if err := json.Unmarshal(raw, &val); err != nil {
			return fmt.Errorf("value for %q must be a string", key)
		}
		out = append(out, KV{Key: key, Value: val})
	}
	*o = out
	return nil
}

// MarshalJSON encodes the pairs as a JSON object in order.
func (o OrderedEnv) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, kv := range o {
		if i > 0 {
			buf.WriteByte(',')
		}
		k, err := json.Marshal(kv.Key)
		if err != nil {
			return nil, err
		}
		v, err := json.Marshal(kv.Value)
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

// Get returns the value for key and whether it was present.
func (o OrderedEnv) Get(key string) (string, bool) {
	for _, kv := range o {
		if kv.Key == key {
			return kv.Value, true
		}
	}
	return "", false
}

// Keys returns the keys in order.
func (o OrderedEnv) Keys() []string {
	keys := make([]string, 0, len(o))
	for _, kv := range o {
		keys = append(keys, kv.Key)
	}
	return keys
}

// orderedKeys returns the keys of a JSON object in the order they appear.
func orderedKeys(data []byte) ([]string, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("expected an object")
	}
	var keys []string
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := keyTok.(string)
		keys = append(keys, key)
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return nil, err
		}
	}
	return keys, nil
}
