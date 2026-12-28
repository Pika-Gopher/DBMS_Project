package placement

import (
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
	"golang.org/x/crypto/bcrypt"
)

func TestRecruiterDocumentHashesPassword(t *testing.T) {
	company := primitive.NewObjectID()
	input := map[string]interface{}{"email": "person@example.test", "password": "secure-password"}
	doc, err := recruiterDocument(company, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := doc["password"]; ok {
		t.Fatal("plaintext password was retained")
	}
	hash, ok := doc["passwordHash"].(string)
	if !ok || bcrypt.CompareHashAndPassword([]byte(hash), []byte("secure-password")) != nil {
		t.Fatal("password hash is not usable by login")
	}
	if doc["companyId"] != company || doc["role"] != "rec" {
		t.Fatal("recruiter affiliation is incorrect")
	}
	if _, err := recruiterDocument(company, map[string]interface{}{"password": "short"}); err == nil {
		t.Fatal("short password accepted")
	}
}
