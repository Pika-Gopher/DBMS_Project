package identity

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/crypto/bcrypt"
	"strconv"
	"strings"
)

type AdminService struct{ userCollection *mongo.Collection }

func NewAdminService(db *mongo.Database) *AdminService {
	return &AdminService{userCollection: db.Collection("users")}
}
func (s *AdminService) UserCollection() *mongo.Collection { return s.userCollection }
func normalizeStudent(raw map[string]interface{}, defaultPwdHash string) map[string]interface{} {

	lower := make(map[string]interface{})
	for k, v := range raw {
		lower[strings.ToLower(k)] = v
	}

	out := make(map[string]interface{})

	setString := func(key string, aliases ...string) {

		var val interface{}
		if v, ok := lower[strings.ToLower(key)]; ok {
			val = v
		} else {
			for _, a := range aliases {
				if v, ok := lower[strings.ToLower(a)]; ok {
					val = v
					break
				}
			}
		}
		if val != nil {
			switch t := val.(type) {
			case string:
				out[key] = strings.TrimSpace(t)
			default:
				out[key] = fmt.Sprintf("%v", t)
			}
		}
	}

	setString("firstName")
	setString("lastName")
	setString("email")
	setString("rollNumber", "rollnumber")
	setString("department")
	setString("gender")
	setString("placedStatus", "placedstatus")

	if v, ok := lower["cgpa"]; ok {
		switch t := v.(type) {
		case float64:
			out["cgpa"] = t
		case float32:
			out["cgpa"] = float64(t)
		case int:
			out["cgpa"] = float64(t)
		case int64:
			out["cgpa"] = float64(t)
		case string:
			s := strings.TrimSpace(t)
			if s != "" {
				if f, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64); err == nil {
					out["cgpa"] = f
				} else {

					out["cgpa"] = s
				}
			}
		default:
			out["cgpa"] = t
		}
	}

	if v, ok := lower["skills"]; ok {
		switch t := v.(type) {
		case string:
			s := strings.TrimSpace(t)
			if s == "" {
				out["skills"] = []string{}
			} else {

				var parts []string
				if strings.Contains(s, ";") {
					parts = strings.Split(s, ";")
				} else if strings.Contains(s, ",") {
					parts = strings.Split(s, ",")
				} else {
					parts = strings.Fields(s)
				}
				var skills []string
				for _, p := range parts {
					if p = strings.TrimSpace(p); p != "" {
						skills = append(skills, p)
					}
				}
				out["skills"] = skills
			}
		case []string:
			out["skills"] = t
		case []interface{}:
			var skills []string
			for _, e := range t {
				skills = append(skills, fmt.Sprintf("%v", e))
			}
			out["skills"] = skills
		default:
			out["skills"] = []string{}
		}
	}

	out["role"] = "student"
	if _, ok := lower["passwordhash"]; ok {

		if v := lower["passwordhash"]; v != nil {
			out["passwordHash"] = fmt.Sprintf("%v", v)
		}
	} else {
		out["passwordHash"] = defaultPwdHash
	}

	return out
}

func (as *AdminService) AddStudent(studentData map[string]interface{}) error {

	defaultPwd := "password123"
	pwdHash, _ := bcrypt.GenerateFromPassword([]byte(defaultPwd), bcrypt.DefaultCost)

	normalized := normalizeStudent(studentData, string(pwdHash))
	ctx := context.TODO()
	_, err := as.userCollection.InsertOne(ctx, normalized)
	return err
}

func (as *AdminService) AddStudentsBatch(csvURL string) error {

	data, err := DownloadStudentCSV(csvURL)
	if err != nil {
		return err
	}
	reader := csv.NewReader(bytes.NewReader(data))
	records, err := reader.ReadAll()
	if err != nil {
		return err
	}
	if len(records) < 2 {
		return fmt.Errorf("CSV must have header and at least one row")
	}
	header := records[0]
	var docs []interface{}

	defaultPwd := "password123"
	pwdHash, _ := bcrypt.GenerateFromPassword([]byte(defaultPwd), bcrypt.DefaultCost)

	for _, row := range records[1:] {

		if len(row) == 0 {
			continue
		}
		raw := make(map[string]interface{})
		for i, field := range header {
			if i >= len(row) {
				continue
			}
			raw[field] = strings.TrimSpace(row[i])
		}
		normalized := normalizeStudent(raw, string(pwdHash))
		docs = append(docs, normalized)
	}
	if len(docs) == 0 {
		return fmt.Errorf("No students to insert")
	}

	ctx := context.TODO()
	opts := options.InsertMany().SetOrdered(false)
	_, err = as.userCollection.InsertMany(ctx, docs, opts)
	return err
}
