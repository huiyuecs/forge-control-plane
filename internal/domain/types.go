package domain

import (
	"errors"
	"regexp"
)

type Spec struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Region     string `json:"region"`
	CPU        int    `json:"cpu"`
	MemoryGiB  int    `json:"memoryGiB"`
	TTLMinutes int    `json:"ttlMinutes"`
}

var nameRE = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

func (s Spec) Validate() error {
	if !nameRE.MatchString(s.Name) {
		return errors.New("name must be 1–63 lowercase letters, digits, or internal hyphens")
	}
	if s.Kind != "container" && s.Kind != "vm" {
		return errors.New("kind must be container or vm")
	}
	if s.Region != "us-west" && s.Region != "us-east" {
		return errors.New("unsupported region")
	}
	if s.CPU < 1 || s.CPU > 64 || s.MemoryGiB < 1 || s.MemoryGiB > 512 || s.TTLMinutes < 5 || s.TTLMinutes > 1440 {
		return errors.New("CPU, memory, or TTL is outside the supported range")
	}
	return nil
}

type Step struct {
	Name  string `json:"name"`
	State string `json:"state"`
}
type ResourceRef struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
}

type Request struct {
	ID        string        `json:"id"`
	Spec      Spec          `json:"spec"`
	State     string        `json:"state"`
	Steps     []Step        `json:"steps"`
	Simulated bool          `json:"simulated"`
	Message   string        `json:"message,omitempty"`
	Resources []ResourceRef `json:"resources,omitempty"`
}
