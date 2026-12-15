package parser

import (
	cdevents "github.com/cdevents/sdk-go/pkg/api"
	cdeventsv04 "github.com/cdevents/sdk-go/pkg/api/v04"
)

type Json struct{}

func (cdej *Json) Parse(data []byte) (cdevents.CDEvent, error) {
	return cdeventsv04.NewFromJsonBytes(data)
}
