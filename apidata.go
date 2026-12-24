package dpay

import (
	"math"
	"strconv"

	"github.com/dpayglobal/dpay-go-sdk/internal/php"
)

// phpArray reports whether value is what PHP json_decode turns into an array: a
// JSON object or a list. A list yields an empty object, because the SDK reads
// only string keys from it.
func phpArray(value any) (map[string]any, bool) {
	switch typed := value.(type) {
	case map[string]any:
		return typed, true
	case []any:
		return map[string]any{}, true
	}
	return nil, false
}

// phpObject returns value as an object, or an empty one when it is not an array.
func phpObject(value any) map[string]any {
	if object, ok := phpArray(value); ok {
		return object
	}
	return map[string]any{}
}

// strictString returns data[key] only when it is a JSON string (PHP is_string);
// numbers and booleans give an empty string, unlike stringField.
func strictString(data map[string]any, key string) string {
	value, _ := data[key].(string)
	return value
}

// jsonInt returns value as an integer when it is a JSON integer (PHP is_int).
// encoding/json decodes every number as float64, so an integral float such as
// 5.0 counts as well.
func jsonInt(value any) (int64, bool) {
	switch typed := value.(type) {
	case int:
		return int64(typed), true
	case int64:
		return typed, true
	case float64:
		if typed != math.Trunc(typed) || typed < -9.223372036854775808e18 || typed >= 9.223372036854775808e18 {
			return 0, false
		}
		return int64(typed), true
	}
	return 0, false
}

// isJSONIntegerOne reports whether value is the JSON integer 1, the way the API
// sends its 0/1 payout flags; strings ("1"), booleans and other numbers are
// false. encoding/json decodes every number as float64, so a JSON 1.0 cannot be
// told apart and counts as well (like jsonInt).
func isJSONIntegerOne(value any) bool {
	integer, ok := jsonInt(value)
	return ok && integer == 1
}

// digitsInt converts a string of ASCII digits to an integer (PHP ctype_digit
// followed by an int cast, which saturates on overflow).
func digitsInt(value any) (int64, bool) {
	text, ok := value.(string)
	if !ok || text == "" {
		return 0, false
	}
	for index := 0; index < len(text); index++ {
		if text[index] < '0' || text[index] > '9' {
			return 0, false
		}
	}
	parsed, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return math.MaxInt64, true
	}
	return parsed, true
}

func optionalJSONInt(data map[string]any, key string) *int64 {
	if value, ok := jsonInt(data[key]); ok {
		return &value
	}
	return nil
}

func stringField(data map[string]any, key string) string {
	value, exists := data[key]
	if !exists || !php.IsScalar(value) {
		return ""
	}
	return php.Strval(value)
}

func boolField(data map[string]any, key string) bool {
	switch value := data[key].(type) {
	case bool:
		return value
	case float64:
		return value != 0
	case string:
		return value != "" && value != "0"
	}
	return false
}

func intField(data map[string]any, key string) int64 {
	value, exists := data[key]
	if !exists {
		return 0
	}
	return php.Int(value)
}

func objectField(data map[string]any, key string) map[string]any {
	if value, ok := data[key].(map[string]any); ok {
		return value
	}
	return map[string]any{}
}

func arrayField(data map[string]any, key string) []any {
	if value, ok := data[key].([]any); ok {
		return value
	}
	return nil
}

func moneyField(data map[string]any, key string, currency Currency) Money {
	value, exists := data[key]
	if !exists {
		value = float64(0)
	}
	if money, ok := moneyFromAPI(value, currency); ok {
		return money
	}
	zero, _ := NewMoney(0, currency)
	return zero
}

func optionalInt(data map[string]any, key string) *int64 {
	value, present := data[key]
	if !present || value == nil {
		return nil
	}
	converted := intField(data, key)
	return &converted
}

func marshalRaw(data map[string]any) string {
	encoded, err := php.Encode(data, false)
	if err != nil {
		return ""
	}
	return string(encoded)
}

// stringOrInt returns data[key] when it is a JSON string or integer (PHP
// is_string || is_int, the integer as a decimal string), else an empty string.
func stringOrInt(data map[string]any, key string) string {
	switch value := data[key].(type) {
	case string:
		return value
	case float64, int, int64:
		if integer, ok := jsonInt(value); ok {
			return strconv.FormatInt(integer, 10)
		}
	}
	return ""
}

// numericInt returns data[key] cast to an integer when it is a number or a
// numeric string (PHP is_numeric followed by an int cast), else fallback.
func numericInt(data map[string]any, key string, fallback int64) int64 {
	value, exists := data[key]
	if !exists || !php.IsNumeric(value) {
		return fallback
	}
	return php.Int(value)
}

// objectOrNil returns data[key] as an object when it is a JSON object or list
// (PHP is_array), else nil.
func objectOrNil(data map[string]any, key string) map[string]any {
	if object, ok := phpArray(data[key]); ok {
		return object
	}
	return nil
}

// currencyCode returns data[key] when it is a valid currency code, else fallback.
func currencyCode(data map[string]any, key string, fallback Currency) Currency {
	if code, ok := data[key].(string); ok && Currency(code).Valid() {
		return Currency(code)
	}
	return fallback
}

// isTrue reports whether data[key] is the JSON value true (unlike boolField).
func isTrue(data map[string]any, key string) bool {
	value, _ := data[key].(bool)
	return value
}

// optionalBool returns data[key] when it is a JSON boolean, else nil.
func optionalBool(data map[string]any, key string) *bool {
	if value, ok := data[key].(bool); ok {
		return &value
	}
	return nil
}

// jsonIntOrZero returns data[key] when it is a JSON integer, else 0 (unlike intField).
func jsonIntOrZero(data map[string]any, key string) int64 {
	value, _ := jsonInt(data[key])
	return value
}

// decimalMoney returns an amount sent as a JSON number in major units, in the
// currency of the same object; 0 when missing.
func decimalMoney(data map[string]any, key string) Money {
	return moneyField(data, key, objectCurrency(data))
}

// decimalString returns a decimal amount in major units as a string. The API may
// send it as a string or as a JSON number, which is written with 2 decimal
// places; "0.00" when missing.
func decimalString(data map[string]any, key string) string {
	switch value := data[key].(type) {
	case string:
		if value != "" {
			return value
		}
	case float64:
		return strconv.FormatFloat(value, 'f', 2, 64)
	}
	return "0.00"
}

// model builds the model of the object data[key], nil when the API sent none.
func model[T any](data map[string]any, key string, build func(map[string]any) *T) *T {
	if object := objectOrNil(data, key); object != nil {
		return build(object)
	}
	return nil
}

// models builds the models of the objects in the list data[key].
func models[T any](data map[string]any, key string, build func(map[string]any) *T) []*T {
	list := []*T{}
	for _, item := range arrayField(data, key) {
		if object, ok := phpArray(item); ok {
			list = append(list, build(object))
		}
	}
	return list
}
