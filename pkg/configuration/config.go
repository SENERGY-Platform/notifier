/*
 * Copyright 2021 InfAI (CC SES)
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *    http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package configuration

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

type Config struct {
	ApiPort                       string `json:"api_port"`
	MongoUrl                      string `json:"mongo_url"`
	MongoUser                     string `json:"mongo_user"`
	MongoPassword                 string `json:"mongo_password" config:"secret"`
	MongoAuthSource               string `json:"mongo_auth_source"`
	MongoDatabase                 string `json:"mongo_database"`
	MongoNotificationCollection   string `json:"mongo_notification_collection"`
	MongoBrokerCollection         string `json:"mongo_broker_collection"`
	MongoPlatformBrokerCollection string `json:"mongo_platformbroker_collection"`
	MongoSettingsCollection       string `json:"mongo_settings_collection"`
	Debug                         bool   `json:"debug"`
	JwtSigningKey                 string `json:"jwt_signing_key"` //without -----BEGIN PUBLIC KEY-----
	WsPingPeriod                  string `json:"ws_ping_period"`
	PlatformMqttAddress           string `json:"platform_mqtt_address"`
	PlatformMqttUser              string `json:"platform_mqtt_user"`
	PlatformMqttPw                string `json:"platform_mqtt_pw" config:"secret"`
	PlatformMqttQos               uint8  `json:"platform_mqtt_qos"`
	PlatformMqttBasetopic         string `json:"platform_mqtt_basetopic"`
	MqttClientPrefix              string `json:"mqtt_client_prefix"`
	// Lets brokers that users configure resolve to internal addresses. Only for
	// tests and local runs, where the broker is a container on localhost.
	MqttUserBrokerAllowInternal bool `json:"mqtt_user_broker_allow_internal"`

	KeycloakUrl          string `json:"keycloak_url"`
	KeycloakRealm        string `json:"keycloak_realm"`
	KeycloakClientId     string `json:"keycloak_client_id"`
	KeycloakClientSecret string `json:"keycloak_client_secret" config:"secret"`
	VaultUrl             string `json:"vault_url"`
	VaultRole            string `json:"vault_role"`
	VaultEngineBroker    string `json:"vault_engine_broker"`
	VaultEngineFcm       string `json:"vault_engine_fcm"`
	VaultCleanupKeys     bool   `json:"vault_cleanup_keys"`
	VaultEnsureMigration bool   `json:"vault_ensure_migration"`

	FcmProjectId string `json:"fcm_project_id"`
	FcmIamId     string `json:"fcm_iam_id"`

	MailpitHostPort string `json:"mailpit_host_port"`
	EmailFrom       string `json:"email_from"`

	LogHandler string `json:"log_handler"`
}

// loads config from json in location and used environment variables (e.g ZookeeperUrl --> ZOOKEEPER_URL)
func Load(location string) (config Config, err error) {
	file, err := os.Open(location)
	if err != nil {
		log.Println("error on config load: ", err)
		return config, err
	}
	config = Config{
		MongoUrl:        "mongodb://localhost:27017",
		MongoAuthSource: "admin",
		MongoDatabase:   "notifier",
	}
	decoder := json.NewDecoder(file)
	err = decoder.Decode(&config)
	if err != nil {
		log.Println("invalid config json: ", err)
		return config, err
	}
	handleEnvironmentVars(&config)
	return config, nil
}

func isSecret(field reflect.StructField) bool {
	return strings.Contains(field.Tag.Get("config"), "secret")
}

// plainConfig has none of Config's methods, so formatting it does not recurse.
type plainConfig Config

// masked returns a copy in which every non-empty field tagged config:"secret" is replaced.
func (c Config) masked() plainConfig {
	v := reflect.ValueOf(&c).Elem()
	for i := 0; i < v.NumField(); i++ {
		if isSecret(v.Type().Field(i)) && v.Field(i).Kind() == reflect.String && v.Field(i).String() != "" {
			v.Field(i).SetString("***")
		}
	}
	return plainConfig(c)
}

func (c Config) MarshalJSON() ([]byte, error) {
	return json.Marshal(c.masked())
}

func (c Config) String() string {
	return fmt.Sprintf("%+v", c.masked())
}

func (c Config) GoString() string {
	return fmt.Sprintf("%#v", c.masked())
}

var camel = regexp.MustCompile("(^[^A-Z]*|[A-Z]*)([A-Z][^A-Z]+|$)")

func fieldNameToEnvName(s string) string {
	var a []string
	for _, sub := range camel.FindAllStringSubmatch(s, -1) {
		if sub[1] != "" {
			a = append(a, sub[1])
		}
		if sub[2] != "" {
			a = append(a, sub[2])
		}
	}
	return strings.ToUpper(strings.Join(a, "_"))
}

// preparations for docker
func handleEnvironmentVars(config *Config) {
	configValue := reflect.Indirect(reflect.ValueOf(config))
	configType := configValue.Type()
	for index := 0; index < configType.NumField(); index++ {
		fieldName := configType.Field(index).Name
		envName := fieldNameToEnvName(fieldName)
		envValue := os.Getenv(envName)
		if envValue != "" {
			if !isSecret(configType.Field(index)) {
				fmt.Println("use environment variable: ", envName, " = ", envValue)
			}
			if configValue.FieldByName(fieldName).Kind() == reflect.Int64 {
				i, _ := strconv.ParseInt(envValue, 10, 64)
				configValue.FieldByName(fieldName).SetInt(i)
			}
			if configValue.FieldByName(fieldName).Kind() == reflect.Uint8 {
				i, _ := strconv.ParseUint(envValue, 10, 8)
				configValue.FieldByName(fieldName).SetUint(i)
			}
			if configValue.FieldByName(fieldName).Kind() == reflect.String {
				configValue.FieldByName(fieldName).SetString(envValue)
			}
			if configValue.FieldByName(fieldName).Kind() == reflect.Bool {
				b, _ := strconv.ParseBool(envValue)
				configValue.FieldByName(fieldName).SetBool(b)
			}
			if configValue.FieldByName(fieldName).Kind() == reflect.Float64 {
				f, _ := strconv.ParseFloat(envValue, 64)
				configValue.FieldByName(fieldName).SetFloat(f)
			}
			if configValue.FieldByName(fieldName).Kind() == reflect.Slice {
				val := []string{}
				for _, element := range strings.Split(envValue, ",") {
					val = append(val, strings.TrimSpace(element))
				}
				configValue.FieldByName(fieldName).Set(reflect.ValueOf(val))
			}
			if configValue.FieldByName(fieldName).Kind() == reflect.Map {
				value := map[string]string{}
				for _, element := range strings.Split(envValue, ",") {
					keyVal := strings.Split(element, ":")
					key := strings.TrimSpace(keyVal[0])
					val := strings.TrimSpace(keyVal[1])
					value[key] = val
				}
				configValue.FieldByName(fieldName).Set(reflect.ValueOf(value))
			}
		}
	}
}
