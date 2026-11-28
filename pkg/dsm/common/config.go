/*
 * Copyright 2021 Synology Inc.
 */

package common

import (
	"errors"
	log "github.com/sirupsen/logrus"
	"gopkg.in/yaml.v2"
	"io/ioutil"
)

type ClientInfo struct {
	Host            string `yaml:"host"`
	Port            int    `yaml:"port"`
	Https           bool   `yaml:"https"`
	Username        string `yaml:"username"`
	Password        string `yaml:"password"`
	TLSCACert          string `yaml:"tlsCACert"`
	TLSServerName      string `yaml:"tlsServerName"`
	InsecureSkipVerify bool   `yaml:"insecureSkipVerify"`
}

type SynoInfo struct {
	Clients []ClientInfo `yaml:"clients"`
}

func LoadConfig(configPath string) (*SynoInfo, error) {
	file, err := ioutil.ReadFile(configPath)
	if err != nil {
		log.Errorf("Unable to open config file: %v", err)
		return nil, err
	}

	info := SynoInfo{}
	err = yaml.Unmarshal(file, &info)
	if err != nil {
		// YAML type errors can contain values from the credential file.
		return nil, errors.New("invalid DSM config YAML")
	}

	return &info, nil
}
