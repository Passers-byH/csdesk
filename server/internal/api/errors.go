package api

import "errors"

var errUnauthorized = errors.New("unauthorized")

func errBadRequest(msg string) error {
	return errors.New(msg)
}
