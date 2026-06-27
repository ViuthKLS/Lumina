package lumina

import (
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

// ValidationError represents a single validation rule failure.
type ValidationError struct {
	Field   string
	Tag     string
	Value   interface{}
	Message string
}

func (e ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

// ValidationErrors is a slice of validation errors that implements the
// error interface by joining all individual error messages.
type ValidationErrors []ValidationError

func (ve ValidationErrors) Error() string {
	msgs := make([]string, len(ve))
	for i, e := range ve {
		msgs[i] = e.Error()
	}
	return strings.Join(msgs, "; ")
}

// Validate validates the exported fields of a struct according to the
// rules specified in its `validate` struct tags.
//
// Supported tag rules (comma-separated):
//
//	required       — value must be non-zero
//	min=<N>        — numeric / string length / slice length minimum
//	max=<N>        — numeric / string length / slice length maximum
//	email          — valid email format (regex check)
//	regex=<pattern>  — value must match the given regex
//
// Example:
//
//	type User struct {
//	    Name  string `validate:"required,min=2,max=50"`
//	    Email string `validate:"required,email"`
//	    Age   int    `validate:"min=0,max=150"`
//	}
func Validate(s interface{}) error {
	v := reflect.ValueOf(s)
	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return fmt.Errorf("Validate: expected struct, got %s", v.Kind())
	}

	var errs ValidationErrors
	t := v.Type()

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		value := v.Field(i)

		// Skip unexported fields.
		if !field.IsExported() {
			continue
		}

		tag := field.Tag.Get("validate")
		if tag == "" {
			continue
		}

		rules := strings.Split(tag, ",")
		for _, rule := range rules {
			rule = strings.TrimSpace(rule)
			if rule == "" {
				continue
			}
			if err := applyRule(field.Name, value, rule); err != nil {
				errs = append(errs, err.(ValidationError))
			}
		}
	}

	if len(errs) > 0 {
		return errs
	}
	return nil
}

// applyRule parses a single rule string (e.g. "min=3" or "required")
// and validates the value against it.
func applyRule(fieldName string, value reflect.Value, rule string) error {
	switch {
	case rule == "required":
		return ruleRequired(fieldName, value)
	case strings.HasPrefix(rule, "min="):
		return ruleMin(fieldName, value, rule[4:])
	case strings.HasPrefix(rule, "max="):
		return ruleMax(fieldName, value, rule[5:])
	case rule == "email":
		return ruleEmail(fieldName, value)
	case strings.HasPrefix(rule, "regex="):
		return ruleRegex(fieldName, value, rule[6:])
	}
	return nil
}

// ---------------------------------------------------------------------------
// Individual rule implementations
// ---------------------------------------------------------------------------

func ruleRequired(fieldName string, value reflect.Value) error {
	switch value.Kind() {
	case reflect.String:
		if value.String() == "" {
			return ValidationError{
				Field: fieldName, Tag: "required",
				Message: "is required",
			}
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if value.Int() == 0 {
			return ValidationError{
				Field: fieldName, Tag: "required",
				Message: "is required",
			}
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if value.Uint() == 0 {
			return ValidationError{
				Field: fieldName, Tag: "required",
				Message: "is required",
			}
		}
	case reflect.Float32, reflect.Float64:
		if value.Float() == 0 {
			return ValidationError{
				Field: fieldName, Tag: "required",
				Message: "is required",
			}
		}
	case reflect.Slice, reflect.Map, reflect.Array:
		if value.Len() == 0 {
			return ValidationError{
				Field: fieldName, Tag: "required",
				Message: "is required",
			}
		}
	case reflect.Ptr, reflect.Interface:
		if value.IsNil() {
			return ValidationError{
				Field: fieldName, Tag: "required",
				Message: "is required",
			}
		}
	}
	return nil
}

func ruleMin(fieldName string, value reflect.Value, param string) error {
	minVal, err := strconv.ParseFloat(param, 64)
	if err != nil {
		return nil // ignore invalid parameter
	}

	switch value.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if float64(value.Int()) < minVal {
			return ValidationError{
				Field: fieldName, Tag: "min",
				Value: value.Interface(), Message: fmt.Sprintf("minimum is %v", minVal),
			}
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if float64(value.Uint()) < minVal {
			return ValidationError{
				Field: fieldName, Tag: "min",
				Value: value.Interface(), Message: fmt.Sprintf("minimum is %v", minVal),
			}
		}
	case reflect.Float32, reflect.Float64:
		if value.Float() < minVal {
			return ValidationError{
				Field: fieldName, Tag: "min",
				Value: value.Interface(), Message: fmt.Sprintf("minimum is %v", minVal),
			}
		}
	case reflect.String:
		if float64(len(value.String())) < minVal {
			return ValidationError{
				Field: fieldName, Tag: "min",
				Value: value.Interface(), Message: fmt.Sprintf("minimum length is %v", minVal),
			}
		}
	case reflect.Slice, reflect.Map, reflect.Array:
		if float64(value.Len()) < minVal {
			return ValidationError{
				Field: fieldName, Tag: "min",
				Value: value.Interface(), Message: fmt.Sprintf("minimum length is %v", minVal),
			}
		}
	}
	return nil
}

func ruleMax(fieldName string, value reflect.Value, param string) error {
	maxVal, err := strconv.ParseFloat(param, 64)
	if err != nil {
		return nil
	}

	switch value.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if float64(value.Int()) > maxVal {
			return ValidationError{
				Field: fieldName, Tag: "max",
				Value: value.Interface(), Message: fmt.Sprintf("maximum is %v", maxVal),
			}
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if float64(value.Uint()) > maxVal {
			return ValidationError{
				Field: fieldName, Tag: "max",
				Value: value.Interface(), Message: fmt.Sprintf("maximum is %v", maxVal),
			}
		}
	case reflect.Float32, reflect.Float64:
		if value.Float() > maxVal {
			return ValidationError{
				Field: fieldName, Tag: "max",
				Value: value.Interface(), Message: fmt.Sprintf("maximum is %v", maxVal),
			}
		}
	case reflect.String:
		if float64(len(value.String())) > maxVal {
			return ValidationError{
				Field: fieldName, Tag: "max",
				Value: value.Interface(), Message: fmt.Sprintf("maximum length is %v", maxVal),
			}
		}
	case reflect.Slice, reflect.Map, reflect.Array:
		if float64(value.Len()) > maxVal {
			return ValidationError{
				Field: fieldName, Tag: "max",
				Value: value.Interface(), Message: fmt.Sprintf("maximum length is %v", maxVal),
			}
		}
	}
	return nil
}

var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

func ruleEmail(fieldName string, value reflect.Value) error {
	if value.Kind() != reflect.String {
		return nil
	}
	if !emailRegex.MatchString(value.String()) {
		return ValidationError{
			Field: fieldName, Tag: "email",
			Value: value.Interface(), Message: "invalid email format",
		}
	}
	return nil
}

func ruleRegex(fieldName string, value reflect.Value, pattern string) error {
	if value.Kind() != reflect.String {
		return nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil // invalid pattern in tag — silently skip
	}
	if !re.MatchString(value.String()) {
		return ValidationError{
			Field: fieldName, Tag: "regex",
			Value: value.Interface(), Message: "does not match required pattern",
		}
	}
	return nil
}
