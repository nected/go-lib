package generators

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/iancoleman/strcase"
)

var tagName = "default"

func GenerateDefaults(t any) {
	val := reflect.ValueOf(t).Elem()
	if val.IsValid() && val.Kind() == reflect.Struct {
		processStruct(val, make(map[string]any))
	}
}

// recursive function to process nested structs
func processStruct(val reflect.Value, structDefaultValues map[string]any) {
	for i := 0; i < val.NumField(); i++ {
		field := val.Field(i)
		structField := val.Type().Field(i)
		tag := structField.Tag.Get(tagName)
		dVal := structDefaultValues[strcase.ToLowerCamel(structField.Name)]
		processField(field, dVal, tag)
	}
}

// processField sets one value from its own `default` tag, then from dVal, the
// value a parent's JSON default gives it (or a list item), which wins.
func processField(field reflect.Value, dVal any, tag string) {
	// An embedded struct of an unexported type is not settable itself, but its
	// exported fields are, so structs are always walked: processStruct only sets
	// what CanSet allows. Anything else that is not settable is skipped.
	if !field.CanSet() && field.Kind() != reflect.Struct {
		return
	}
	switch field.Kind() {
	case reflect.String:
		if tag != "" {
			field.SetString(tag)
		}
		if dVal != nil {
			switch actualDVal := dVal.(type) {
			case string:
				field.SetString(actualDVal)
			}
		}
	case reflect.Bool:
		if tag != "" {
			field.SetBool(strings.ToLower(tag) == "true")
		}
		if dVal != nil {
			switch actualDVal := dVal.(type) {
			case bool:
				field.SetBool(actualDVal)
			}
		}

	case reflect.Int8, reflect.Int16, reflect.Int32:
		if tag != "" {
			field.SetInt(proccessInt64(tag))
		}
		if dVal != nil {
			switch actualDVal := dVal.(type) {
			case int8:
				field.SetInt(int64(actualDVal))
			case int16:
				field.SetInt(int64(actualDVal))
			case int32:
				field.SetInt(int64(actualDVal))
			case float64:
				field.SetInt(int64(actualDVal))
			}
		}

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if tag != "" {
			field.SetUint(proccessUint64(tag))
		}
		if dVal != nil {
			switch actualDVal := dVal.(type) {
			case uint:
				field.SetUint(uint64(actualDVal))
			case uint8:
				field.SetUint(uint64(actualDVal))
			case uint16:
				field.SetUint(uint64(actualDVal))
			case uint32:
				field.SetUint(uint64(actualDVal))
			case uint64:
				field.SetUint(actualDVal)
			case float64:
				if actualDVal >= 0 {
					field.SetUint(uint64(actualDVal))
				}
			}
		}

	case reflect.Int:
		if tag != "" {
			field.SetInt(proccessInt64(tag))
		}
		if dVal != nil {
			switch actualDVal := dVal.(type) {
			case int:
				field.SetInt(int64(actualDVal))
			case float64:
				field.SetInt(int64(actualDVal))
			}
		}

	case reflect.Int64:
		if tag != "" {
			field.SetInt(proccessInt64(tag))
		}
		if dVal != nil {
			switch actualDVal := dVal.(type) {
			case int:
				field.SetInt(int64(actualDVal))
			case int64:
				field.SetInt(int64(actualDVal))
			case float64:
				field.SetInt(int64(actualDVal))
			case string:
				d, _ := time.ParseDuration(actualDVal)
				field.SetInt(d.Nanoseconds())
			}
		}
	case reflect.Float64, reflect.Float32:
		if tag != "" {
			v, _ := strconv.ParseFloat(tag, 64)
			field.SetFloat(v)
		}
		if dVal != nil {
			switch actualDVal := dVal.(type) {
			case float64:
				field.SetFloat(actualDVal)
			case float32:
				field.SetFloat(float64(actualDVal))
			}
		}
	case reflect.Struct:
		dValue := make(map[string]any)
		if tag != "" {
			_ = json.Unmarshal([]byte(tag), &dValue)
		}
		// a parent's JSON (or a list item) overrides keys of the struct's own tag
		if m, ok := dVal.(map[string]any); ok {
			for k, v := range m {
				dValue[k] = v
			}
		}
		processStruct(field, dValue)
	case reflect.Map:
		// the tag holds JSON, e.g. `default:"{\"k\":\"v\"}"`
		if tag != "" {
			setFromJSON(field, []byte(tag))
		}
		if dVal != nil {
			if b, err := json.Marshal(dVal); err == nil {
				setFromJSON(field, b)
			}
		}
	case reflect.Slice, reflect.Array:
		// the tag holds a JSON list, e.g. `default:"[\"1s\",\"2m\"]"`. Items are
		// set one by one like single fields, so durations can be strings and
		// struct items get their own field defaults.
		if tag != "" {
			var items []any
			if err := json.Unmarshal([]byte(tag), &items); err == nil {
				processList(field, items)
			}
		}
		if items, ok := dVal.([]any); ok {
			processList(field, items)
		}
	}
}

// processList replaces a slice with one item per entry, or fills a fixed-size
// array from the start (extra entries are dropped).
func processList(field reflect.Value, items []any) {
	if field.Kind() == reflect.Slice {
		list := reflect.MakeSlice(field.Type(), len(items), len(items))
		for i, item := range items {
			processField(list.Index(i), item, "")
		}
		field.Set(list)
		return
	}
	for i := 0; i < field.Len(); i++ {
		elem := field.Index(i)
		elem.Set(reflect.Zero(elem.Type()))
		if i < len(items) {
			processField(elem, items[i], "")
		}
	}
}

// setFromJSON decodes data into a fresh value of field's type and assigns it,
// leaving the field untouched if the JSON doesn't fit that type.
func setFromJSON(field reflect.Value, data []byte) {
	if !field.CanSet() {
		return
	}
	v := reflect.New(field.Type())
	if err := json.Unmarshal(data, v.Interface()); err != nil {
		return
	}
	field.Set(v.Elem())
}

func proccessInt64(tag string) int64 {
	d, err := time.ParseDuration(tag)
	if err == nil {
		return d.Nanoseconds()
	}
	v, _ := strconv.ParseInt(tag, 10, 64)
	return v
}

func proccessUint64(tag string) uint64 {
	v, _ := strconv.ParseUint(tag, 10, 64)
	return v
}
