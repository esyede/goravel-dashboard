package models

import (
	"database/sql/driver"
	"fmt"
)

// JSON stores a nullable JSON document in a jsonb column (empty = NULL).
type JSON string

func (j JSON) Value() (driver.Value, error) {
	if j == "" {
		return nil, nil
	}

	return string(j), nil
}

func (j *JSON) Scan(src any) error {
	switch value := src.(type) {
	case nil:
		*j = ""
	case []byte:
		*j = JSON(value)
	case string:
		*j = JSON(value)
	default:
		return fmt.Errorf("scan json: %T", src)
	}

	return nil
}
