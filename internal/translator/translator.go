package translator

import (
	cdevents "github.com/cdevents/sdk-go/pkg/api"
)

type Translator interface {
	Parse(data []byte) (cdevents.CDEvent, error)
}
