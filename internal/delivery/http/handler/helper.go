package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/fazriegi/netbase-be/internal/delivery/http/middleware"
	"github.com/fazriegi/netbase-be/pkg"
	"github.com/fazriegi/netbase-be/pkg/constant"
)

func decodeJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	if err := json.NewDecoder(r.Body).Decode(dest); err != nil {
		if errors.Is(err, middleware.ErrRequestBodyTooLarge) {
			pkg.NewResponse(http.StatusRequestEntityTooLarge, constant.ErrInvalidRequest, nil, nil).HTTP(w)
			return false
		}
		pkg.NewResponse(http.StatusBadRequest, constant.ErrInvalidJson, nil, nil).HTTP(w)
		return false
	}
	return true
}
