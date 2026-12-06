package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
)

const maxBodyBytes = 1 << 20

// Validator is implemented by request structs.
type Validator interface {
	Validate() Errors
}

// Decode reads a JSON body (max 1 MB) into dst and, when dst is a Validator,
// validates it. The returned error is an *Error ready for WriteError.
func Decode(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var typeErr *json.UnmarshalTypeError
		var tooBig *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF):
			return BadRequest("request body is empty")
		case errors.As(err, &tooBig):
			return NewError(http.StatusRequestEntityTooLarge, CodeBadRequest, "request body is too large")
		case errors.As(err, &typeErr) && typeErr.Field != "":
			return FieldError(typeErr.Field, fmt.Sprintf("must be a %s", typeErr.Type))
		default:
			return BadRequest("request body must be valid JSON")
		}
	}
	if v, ok := dst.(Validator); ok {
		if errs := v.Validate(); errs.Any() {
			return Validation(errs)
		}
	}
	return nil
}

// PathID reads a positive integer path value, e.g. {id}.
func PathID(r *http.Request, name string) (int64, error) {
	n, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || n <= 0 {
		return 0, BadRequest(name + " must be a positive integer")
	}
	return n, nil
}
