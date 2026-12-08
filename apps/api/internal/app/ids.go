package app

import "github.com/google/uuid"

func newID() string {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.NewString()
	}
	return id.String()
}

func validUUID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil
}
