package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"backend/internal/communication"
	"backend/internal/placement"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/crypto/bcrypt"
)

// Remote use requires a separate explicit test URI; all writes target a freshly
// generated database, never the database name embedded in the connection URI.
var integrationDatabaseName = "cn_test_" + primitive.NewObjectID().Hex()

func integrationMongoURI() string {
	if uri := os.Getenv("CAMPUSNEST_TEST_MONGO_URI"); uri != "" && os.Getenv("CAMPUSNEST_ALLOW_REMOTE_TEST") == "1" {
		return uri
	}
	return "mongodb://127.0.0.1:27017/?directConnection=true"
}

func TestNotificationBackfillMongo(t *testing.T) {
	if os.Getenv("CAMPUSNEST_LOCAL_MONGO_TEST") != "1" {
		t.Skip("MongoDB integration test disabled")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(integrationMongoURI()).SetServerSelectionTimeout(8*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Disconnect(context.Background()); err != nil {
			t.Errorf("disconnect: %v", err)
		}
	})
	if err := client.Ping(ctx, nil); err != nil {
		t.Fatalf("test MongoDB unavailable: %v", err)
	}
	db := client.Database(integrationDatabaseName)
	userID, notificationID := primitive.NewObjectID(), primitive.NewObjectID()
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := db.Collection("users").DeleteOne(cleanup, bson.M{"_id": userID}); err != nil {
			t.Error(err)
		}
		if _, err := db.Collection("notifications").DeleteMany(cleanup, bson.M{"recipient_id": userID}); err != nil {
			t.Error(err)
		}
	})
	_, err = db.Collection("users").InsertOne(ctx, bson.M{"_id": userID, "notifications": bson.A{bson.M{"_id": notificationID, "subject": "Legacy", "message": "Test", "isRead": false, "createdAt": time.Now()}}})
	if err != nil {
		t.Fatal(err)
	}
	users, count, err := communication.Backfill(ctx, db, false)
	if err != nil || users != 1 || count != 1 {
		t.Fatalf("dry run: %d %d %v", users, count, err)
	}
	countBefore, err := db.Collection("notifications").CountDocuments(ctx, bson.M{})
	if err != nil || countBefore != 0 {
		t.Fatalf("dry run wrote data: %d %v", countBefore, err)
	}
	for i := 0; i < 2; i++ {
		users, count, err = communication.Backfill(ctx, db, true)
		if err != nil || users != 1 || count != 1 {
			t.Fatalf("backfill: %d %d %v", users, count, err)
		}
	}
	countAfter, err := db.Collection("notifications").CountDocuments(ctx, bson.M{})
	if err != nil || countAfter != 1 {
		t.Fatalf("backfill not idempotent: %d %v", countAfter, err)
	}
	if users, count, err := communication.VerifyBackfill(ctx, db); err != nil || users != 1 || count != 1 {
		t.Fatalf("verify backfill: %d %d %v", users, count, err)
	}
	extraID := bson.D{{Key: "recipient", Value: userID}, {Key: "notification", Value: primitive.NewObjectID()}}
	if _, err := db.Collection("notifications").InsertOne(ctx, bson.M{"_id": extraID, "recipient_id": userID}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := communication.VerifyBackfill(ctx, db); err == nil {
		t.Fatal("extra destination record did not fail verification")
	}
	if _, err := db.Collection("notifications").DeleteOne(ctx, bson.M{"_id": extraID}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("users").UpdateOne(ctx, bson.M{"_id": userID}, bson.M{"$set": bson.M{"notifications.0.isRead": true}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := communication.Backfill(ctx, db, true); err == nil {
		t.Fatal("mismatched notification did not stop backfill")
	}
	if _, err := db.Collection("users").UpdateOne(ctx, bson.M{"_id": userID}, bson.M{"$set": bson.M{"notifications": "invalid"}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := communication.Backfill(ctx, db, false); err == nil {
		t.Fatal("malformed legacy notifications did not stop scan")
	}
}

func TestShortlistedResumeCompanyScopeMongo(t *testing.T) {
	if os.Getenv("CAMPUSNEST_LOCAL_MONGO_TEST") != "1" {
		t.Skip("MongoDB integration test disabled")
	}
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(integrationMongoURI()).SetServerSelectionTimeout(8*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Disconnect(context.Background()); err != nil {
			t.Errorf("disconnect: %v", err)
		}
	})
	if err := client.Ping(ctx, nil); err != nil {
		t.Fatalf("test MongoDB unavailable: %v", err)
	}
	db := client.Database(integrationDatabaseName)
	company, otherCompany, job, otherJob := primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID()
	student, otherStudent := primitive.NewObjectID(), primitive.NewObjectID()
	valid, wrongOwner, otherResume := primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID()
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, item := range []struct {
			name   string
			filter bson.M
		}{
			{"applications", bson.M{"job_id": bson.M{"$in": bson.A{job, otherJob}}}},
			{"jobs", bson.M{"_id": bson.M{"$in": bson.A{job, otherJob}}}},
			{"resumes", bson.M{"_id": bson.M{"$in": bson.A{valid, wrongOwner, otherResume}}}},
		} {
			if _, err := db.Collection(item.name).DeleteMany(c, item.filter); err != nil {
				t.Errorf("cleanup %s: %v", item.name, err)
			}
		}
	})
	if _, err := db.Collection("jobs").InsertMany(ctx, []interface{}{bson.M{"_id": job, "company_name": bson.M{"companyId": company}}, bson.M{"_id": otherJob, "company_name": bson.M{"companyId": otherCompany}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("resumes").InsertMany(ctx, []interface{}{bson.M{"_id": valid, "student_id": student, "file_url": "https://res.cloudinary.com/test/one.pdf"}, bson.M{"_id": wrongOwner, "student_id": otherStudent, "file_url": "https://res.cloudinary.com/test/two.pdf"}, bson.M{"_id": otherResume, "student_id": student, "file_url": "https://res.cloudinary.com/test/three.pdf"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("applications").InsertMany(ctx, []interface{}{bson.M{"student_id": student, "job_id": job, "resume_id": valid, "status": "shortlisted"}, bson.M{"student_id": otherStudent, "job_id": job, "resume_id": valid, "status": "shortlisted"}, bson.M{"student_id": student, "job_id": otherJob, "resume_id": otherResume, "status": "shortlisted"}}); err != nil {
		t.Fatal(err)
	}
	entries, err := placement.ShortlistedResumes(ctx, db, company)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ID != valid {
		t.Fatalf("resume authorization failed: %+v", entries)
	}
}

func TestStudentApplicationWorkflowLocalMongo(t *testing.T) {
	if os.Getenv("CAMPUSNEST_LOCAL_MONGO_TEST") != "1" {
		t.Skip("set CAMPUSNEST_LOCAL_MONGO_TEST=1 to run against local MongoDB")
	}
	t.Setenv("JWT_SECRET", "integration-test-only-secret")
	gin.SetMode(gin.TestMode)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(integrationMongoURI()).SetServerSelectionTimeout(8*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Disconnect(context.Background()); err != nil {
			t.Errorf("disconnect: %v", err)
		}
	})
	if err := client.Ping(ctx, nil); err != nil {
		t.Fatalf("local MongoDB unavailable: %v", err)
	}
	db := client.Database(integrationDatabaseName)
	studentID, resumeID, jobID, concurrentJob, otherApplication := primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID()
	// Delete only fixtures created by this test; never drop a database.
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		for _, fixture := range []struct {
			collection string
			filter     bson.M
		}{
			{"applications", bson.M{"student_id": studentID, "job_id": bson.M{"$in": bson.A{jobID, concurrentJob}}}},
			{"applications", bson.M{"_id": otherApplication}},
			{"resumes", bson.M{"_id": resumeID}},
			{"jobs", bson.M{"_id": bson.M{"$in": bson.A{jobID, concurrentJob}}}},
			{"users", bson.M{"_id": studentID}},
		} {
			if _, err := db.Collection(fixture.collection).DeleteMany(cleanupCtx, fixture.filter); err != nil {
				t.Errorf("cleanup %s: %v", fixture.collection, err)
			}
		}
	})
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("resumes").InsertOne(ctx, bson.M{"_id": resumeID, "student_id": studentID, "resume_name": "Test resume", "file_url": "https://example.test/resume.pdf", "uploaded_at": time.Now()}); err != nil {
		t.Fatal(err)
	}
	_, err = db.Collection("users").InsertOne(ctx, bson.M{"_id": studentID, "email": "student@example.test", "passwordHash": string(hash), "role": "student", "firstName": "Test", "activeResumeId": bson.A{resumeID}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Collection("jobs").InsertOne(ctx, bson.M{"_id": jobID, "position": "Test role", "status": "open", "application_deadline": time.Now().Add(24 * time.Hour), "company_name": bson.M{"name": "Test company"}})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	SetupRoutes(router, db)
	ready := httptest.NewRecorder()
	router.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if ready.Code != http.StatusOK {
		t.Fatalf("readiness: %d %s", ready.Code, ready.Body.String())
	}
	request := func(method, path, token string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}
	login := request(http.MethodPost, "/api/v1/auth/login", "", []byte(`{"email":"student@example.test","password":"test-password"}`))
	if login.Code != http.StatusOK {
		t.Fatalf("login: %d %s", login.Code, login.Body.String())
	}
	var result struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &result); err != nil || result.Token == "" {
		t.Fatalf("invalid login response: %v", err)
	}
	jobs := request(http.MethodGet, "/api/v1/student/jobs", result.Token, nil)
	if jobs.Code != http.StatusOK || !bytes.Contains(jobs.Body.Bytes(), []byte("Test role")) {
		t.Fatalf("jobs: %d %s", jobs.Code, jobs.Body.String())
	}
	profile := request(http.MethodGet, "/api/v1/profile/student", result.Token, nil)
	if profile.Code != http.StatusOK || !bytes.Contains(profile.Body.Bytes(), []byte("Test resume")) {
		t.Fatalf("profile: %d %s", profile.Code, profile.Body.String())
	}
	body, _ := json.Marshal(map[string]string{"resume_id": resumeID.Hex()})
	missingJob := request(http.MethodPost, "/api/v1/student/jobs/"+primitive.NewObjectID().Hex()+"/apply", result.Token, body)
	if missingJob.Code != http.StatusNotFound {
		t.Fatalf("missing job: %d %s", missingJob.Code, missingJob.Body.String())
	}
	path := "/api/v1/student/jobs/" + jobID.Hex() + "/apply"
	apply := request(http.MethodPost, path, result.Token, body)
	if apply.Code != http.StatusCreated {
		t.Fatalf("apply: %d %s", apply.Code, apply.Body.String())
	}
	duplicate := request(http.MethodPost, path, result.Token, body)
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate: %d %s", duplicate.Code, duplicate.Body.String())
	}
	var stored struct {
		ID       primitive.ObjectID `bson:"_id"`
		Status   string             `bson:"status"`
		ResumeID primitive.ObjectID `bson:"resume_id"`
	}
	if err := db.Collection("applications").FindOne(ctx, bson.M{"student_id": studentID, "job_id": jobID}).Decode(&stored); err != nil {
		t.Fatal(err)
	}
	if stored.Status != "applied" || stored.ResumeID != resumeID {
		t.Fatalf("unexpected stored application: %+v", stored)
	}
	applications := request(http.MethodGet, "/api/v1/student/applications", result.Token, nil)
	if applications.Code != http.StatusOK || !bytes.Contains(applications.Body.Bytes(), []byte("Test role")) {
		t.Fatalf("applications: %d %s", applications.Code, applications.Body.String())
	}
	details := request(http.MethodGet, "/api/v1/student/applications/"+stored.ID.Hex(), result.Token, nil)
	if details.Code != http.StatusOK || !bytes.Contains(details.Body.Bytes(), []byte("Test role")) {
		t.Fatalf("application detail: %d %s", details.Code, details.Body.String())
	}
	if _, err := db.Collection("applications").InsertOne(ctx, bson.M{"_id": otherApplication, "student_id": primitive.NewObjectID(), "job_id": jobID, "status": "applied"}); err != nil {
		t.Fatal(err)
	}
	otherDetails := request(http.MethodGet, "/api/v1/student/applications/"+otherApplication.Hex(), result.Token, nil)
	if otherDetails.Code != http.StatusNotFound {
		t.Fatalf("other student's application: %d %s", otherDetails.Code, otherDetails.Body.String())
	}
	if _, err := db.Collection("jobs").InsertOne(ctx, bson.M{"_id": concurrentJob, "position": "Concurrent job", "status": "open", "application_deadline": time.Now().Add(time.Hour), "company_name": bson.M{"name": "Test company"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("applications").Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "student_id", Value: 1}, {Key: "job_id", Value: 1}}, Options: options.Index().SetUnique(true)}); err != nil {
		t.Fatal(err)
	}
	results := make(chan int, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			response := request(http.MethodPost, "/api/v1/student/jobs/"+concurrentJob.Hex()+"/apply", result.Token, body)
			results <- response.Code
		}()
	}
	wg.Wait()
	close(results)
	created, conflicts := 0, 0
	for status := range results {
		if status == http.StatusCreated {
			created++
		} else if status == http.StatusConflict {
			conflicts++
		} else {
			t.Fatalf("unexpected concurrent status %d", status)
		}
	}
	if created != 1 || conflicts != 1 {
		t.Fatalf("concurrent submissions: created=%d conflicts=%d", created, conflicts)
	}
}

func TestTPODepartmentScopeLocalMongo(t *testing.T) {
	if os.Getenv("CAMPUSNEST_LOCAL_MONGO_TEST") != "1" {
		t.Skip("set CAMPUSNEST_LOCAL_MONGO_TEST=1 to run against local MongoDB")
	}
	t.Setenv("JWT_SECRET", "integration-test-only-secret")
	t.Setenv("NOTIFICATIONS_COLLECTION_ENABLED", "true")
	gin.SetMode(gin.TestMode)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(integrationMongoURI()).SetServerSelectionTimeout(8*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Disconnect(context.Background()); err != nil {
			t.Errorf("disconnect: %v", err)
		}
	})
	if err := client.Ping(ctx, nil); err != nil {
		t.Fatalf("local MongoDB unavailable: %v", err)
	}
	db := client.Database(integrationDatabaseName)
	tpo, same, other, job, otherJob, unrestrictedJob := primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID()
	createdPosition := "Scoped-" + primitive.NewObjectID().Hex()
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := db.Collection("users").DeleteMany(cleanupCtx, bson.M{"_id": bson.M{"$in": bson.A{tpo, same, other}}}); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		if _, err := db.Collection("applications").DeleteMany(cleanupCtx, bson.M{"job_id": job}); err != nil {
			t.Errorf("application cleanup: %v", err)
		}
		if _, err := db.Collection("jobs").DeleteMany(cleanupCtx, bson.M{"_id": bson.M{"$in": bson.A{job, otherJob, unrestrictedJob}}}); err != nil {
			t.Errorf("job cleanup: %v", err)
		}
		if _, err := db.Collection("jobs").DeleteMany(cleanupCtx, bson.M{"position": createdPosition}); err != nil {
			t.Errorf("created job cleanup: %v", err)
		}
		if _, err := db.Collection("notifications").DeleteMany(cleanupCtx, bson.M{"recipient_id": bson.M{"$in": bson.A{same, other}}}); err != nil {
			t.Errorf("notification cleanup: %v", err)
		}
	})
	_, err = db.Collection("users").InsertMany(ctx, []interface{}{
		bson.M{"_id": tpo, "role": "tpo", "department": "CSE", "email": "tpo@example.test", "passwordHash": string(hash)},
		bson.M{"_id": same, "role": "student", "firstName": "SameDept", "lastName": "Test", "department": "CSE", "passwordHash": "secret-hash"},
		bson.M{"_id": other, "role": "student", "firstName": "OtherDept", "lastName": "Test", "department": "ECE"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("jobs").InsertOne(ctx, bson.M{"_id": job, "position": "Scoped drive", "status": "open", "eligibility": bson.M{"course": bson.A{"CSE"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("jobs").InsertMany(ctx, []interface{}{
		bson.M{"_id": otherJob, "position": "Other only drive", "status": "open", "eligibility": bson.M{"course": bson.A{"ECE"}}},
		bson.M{"_id": unrestrictedJob, "position": "Unrestricted drive", "status": "open"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("applications").InsertMany(ctx, []interface{}{
		bson.M{"_id": primitive.NewObjectID(), "student_id": same, "job_id": job, "status": "selected", "applied_on": time.Now()},
		bson.M{"_id": primitive.NewObjectID(), "student_id": other, "job_id": job, "status": "selected", "applied_on": time.Now()},
	}); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	SetupRoutes(router, db)
	loginRequest := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader([]byte(`{"email":"tpo@example.test","password":"test-password"}`)))
	loginRequest.Header.Set("Content-Type", "application/json")
	loginResponse := httptest.NewRecorder()
	router.ServeHTTP(loginResponse, loginRequest)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("TPO login: %d %s", loginResponse.Code, loginResponse.Body.String())
	}
	var loginResult struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &loginResult); err != nil || loginResult.Token == "" {
		t.Fatalf("invalid TPO login response: %v", err)
	}
	token := loginResult.Token
	request := func(method, path string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	search := request(http.MethodGet, "/api/v1/tpo/students/search", nil)
	if search.Code != 200 || !bytes.Contains(search.Body.Bytes(), []byte("SameDept")) || bytes.Contains(search.Body.Bytes(), []byte("OtherDept")) {
		t.Fatalf("search: %d %s", search.Code, search.Body.String())
	}
	otherSearch := request(http.MethodGet, "/api/v1/tpo/students/search?department=ECE", nil)
	if otherSearch.Code != 403 {
		t.Fatalf("cross-department search: %d", otherSearch.Code)
	}
	for _, path := range []string{"/api/v1/tpo/drives", "/api/v1/tpo/drives/" + job.Hex(), "/api/v1/tpo/drives/" + job.Hex() + "/applications"} {
		response := request(http.MethodGet, path, nil)
		if response.Code != 200 || !bytes.Contains(response.Body.Bytes(), []byte(same.Hex())) || bytes.Contains(response.Body.Bytes(), []byte(other.Hex())) {
			t.Fatalf("drive scope %s: %d %s", path, response.Code, response.Body.String())
		}
	}
	drives := request(http.MethodGet, "/api/v1/tpo/drives", nil)
	if bytes.Contains(drives.Body.Bytes(), []byte("Other only drive")) || !bytes.Contains(drives.Body.Bytes(), []byte("Unrestricted drive")) {
		t.Fatalf("drive department scope: %s", drives.Body.String())
	}
	for _, path := range []string{"/api/v1/tpo/drives/" + otherJob.Hex(), "/api/v1/tpo/drives/" + otherJob.Hex() + "/applications"} {
		response := request(http.MethodGet, path, nil)
		if response.Code != http.StatusNotFound {
			t.Fatalf("cross-department drive %s: %d", path, response.Code)
		}
	}
	blockedDriveUpdate := request(http.MethodPut, "/api/v1/tpo/drives/"+otherJob.Hex()+"/status", []byte(`{"status":"closed"}`))
	if blockedDriveUpdate.Code != http.StatusNotFound {
		t.Fatalf("cross-department drive update: %d", blockedDriveUpdate.Code)
	}
	sharedDriveUpdate := request(http.MethodPut, "/api/v1/tpo/drives/"+unrestrictedJob.Hex()+"/status", []byte(`{"status":"closed"}`))
	if sharedDriveUpdate.Code != http.StatusNotFound {
		t.Fatalf("shared drive update: %d", sharedDriveUpdate.Code)
	}
	newDrive := map[string]interface{}{"position": createdPosition, "description": "Synthetic", "location": "Test", "company_name": map[string]string{"name": "Test"}, "application_deadline": time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339), "eligibility": map[string]interface{}{"course": []string{"ECE"}}}
	bodyDrive, _ := json.Marshal(newDrive)
	denied := request(http.MethodPost, "/api/v1/tpo/drives", bodyDrive)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("cross-department drive create: %d %s", denied.Code, denied.Body.String())
	}
	newDrive["eligibility"] = map[string]interface{}{"course": []string{}}
	bodyDrive, _ = json.Marshal(newDrive)
	createdDrive := request(http.MethodPost, "/api/v1/tpo/drives", bodyDrive)
	if createdDrive.Code != http.StatusCreated {
		t.Fatalf("department drive create: %d %s", createdDrive.Code, createdDrive.Body.String())
	}
	count, err := db.Collection("jobs").CountDocuments(ctx, bson.M{"position": createdPosition, "eligibility.course": bson.A{"CSE"}})
	if err != nil || count != 1 {
		t.Fatalf("created drive scope: %d %v", count, err)
	}
	report := request(http.MethodPost, "/api/v1/tpo/reports", []byte(`{"reportType":"applications"}`))
	if report.Code != 200 || !bytes.Contains(report.Body.Bytes(), []byte(same.Hex())) || bytes.Contains(report.Body.Bytes(), []byte(other.Hex())) || bytes.Contains(report.Body.Bytes(), []byte("secret-hash")) {
		t.Fatalf("application report scope: %d %s", report.Code, report.Body.String())
	}
	crossReport := request(http.MethodPost, "/api/v1/tpo/reports", []byte(`{"reportType":"placement","department":"ECE"}`))
	if crossReport.Code != 403 {
		t.Fatalf("cross-department report: %d %s", crossReport.Code, crossReport.Body.String())
	}
	export := request(http.MethodGet, "/api/v1/tpo/reports/export?type=applications&format=csv", nil)
	if export.Code != http.StatusOK || !bytes.Contains(export.Body.Bytes(), []byte("/api/v1/tpo/reports/download/applications.csv")) {
		t.Fatalf("export: %d %s", export.Code, export.Body.String())
	}
	csvReport := request(http.MethodGet, "/api/v1/tpo/reports/download/applications.csv", nil)
	if csvReport.Code != http.StatusOK || !bytes.Contains(csvReport.Body.Bytes(), []byte("SameDept")) || bytes.Contains(csvReport.Body.Bytes(), []byte("OtherDept")) || bytes.Contains(csvReport.Body.Bytes(), []byte("secret-hash")) {
		t.Fatalf("CSV export scope: %d %s", csvReport.Code, csvReport.Body.String())
	}
	pdfReport := request(http.MethodGet, "/api/v1/tpo/reports/download/applications.pdf", nil)
	if pdfReport.Code != http.StatusOK || !bytes.HasPrefix(pdfReport.Body.Bytes(), []byte("%PDF-1.4")) || bytes.Contains(pdfReport.Body.Bytes(), []byte("OtherDept")) {
		t.Fatalf("PDF export scope: %d", pdfReport.Code)
	}
	dashboard := request(http.MethodGet, "/api/v1/dashboard/tpo", nil)
	if dashboard.Code != 200 || bytes.Contains(dashboard.Body.Bytes(), []byte("OtherDept")) {
		t.Fatalf("dashboard scope: %d %s", dashboard.Code, dashboard.Body.String())
	}
	var dashboardData struct {
		Overview struct {
			TotalStudents int `json:"totalStudents"`
		} `json:"overview"`
		ApplicationStats struct {
			TotalApplications int `json:"totalApplications"`
		} `json:"applicationStats"`
	}
	if err := json.Unmarshal(dashboard.Body.Bytes(), &dashboardData); err != nil {
		t.Fatal(err)
	}
	if dashboardData.Overview.TotalStudents != 1 || dashboardData.ApplicationStats.TotalApplications != 1 {
		t.Fatalf("unexpected department totals: %+v", dashboardData)
	}
	body, _ := json.Marshal(map[string]interface{}{"subject": "Test", "message": "Test", "studentIds": []string{same.Hex(), other.Hex()}})
	preview := request(http.MethodPost, "/api/v1/tpo/notifications/preview", body)
	if preview.Code != 200 || bytes.Contains(preview.Body.Bytes(), []byte("OtherDept")) {
		t.Fatalf("preview: %d %s", preview.Code, preview.Body.String())
	}
	send := request(http.MethodPost, "/api/v1/tpo/notifications", body)
	if send.Code != 206 {
		t.Fatalf("send: %d %s", send.Code, send.Body.String())
	}
	var outside struct {
		Notifications []bson.M `bson:"notifications"`
	}
	if err := db.Collection("users").FindOne(ctx, bson.M{"_id": other}).Decode(&outside); err != nil {
		t.Fatal(err)
	}
	if len(outside.Notifications) != 0 {
		t.Fatal("notification sent to another department")
	}
	count, err = db.Collection("notifications").CountDocuments(ctx, bson.M{"recipient_id": same})
	if err != nil || count != 1 {
		t.Fatalf("expected one collection notification: %d %v", count, err)
	}
	count, err = db.Collection("notifications").CountDocuments(ctx, bson.M{"recipient_id": other})
	if err != nil || count != 0 {
		t.Fatalf("unexpected cross-department notification: %d %v", count, err)
	}
	history := request(http.MethodGet, "/api/v1/tpo/notifications", nil)
	if history.Code != 200 || !bytes.Contains(history.Body.Bytes(), []byte("SameDept")) || bytes.Contains(history.Body.Bytes(), []byte("OtherDept")) {
		t.Fatalf("notification history: %d %s", history.Code, history.Body.String())
	}
	studentToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": same.Hex(), "role": "student", "exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte("integration-test-only-secret"))
	if err != nil {
		t.Fatal(err)
	}
	studentReq := httptest.NewRequest(http.MethodGet, "/api/v1/student/notifications", nil)
	studentReq.Header.Set("Authorization", "Bearer "+studentToken)
	studentResponse := httptest.NewRecorder()
	router.ServeHTTP(studentResponse, studentReq)
	if studentResponse.Code != 200 || !bytes.Contains(studentResponse.Body.Bytes(), []byte("Test")) {
		t.Fatalf("student notifications: %d %s", studentResponse.Code, studentResponse.Body.String())
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		count, err = db.Collection("notifications").CountDocuments(ctx, bson.M{"recipient_id": same, "notification.isRead": true})
		if err == nil && count == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("notification was not marked read: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestAdminRecruiterWorkflowLocalMongo(t *testing.T) {
	if os.Getenv("CAMPUSNEST_LOCAL_MONGO_TEST") != "1" {
		t.Skip("set CAMPUSNEST_LOCAL_MONGO_TEST=1 to run against local MongoDB")
	}
	t.Setenv("JWT_SECRET", "integration-test-only-secret")
	t.Setenv("STATUS_CORRECTION_ENFORCED", "true")
	gin.SetMode(gin.TestMode)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(integrationMongoURI()).SetServerSelectionTimeout(8*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Disconnect(context.Background()); err != nil {
			t.Errorf("disconnect: %v", err)
		}
	})
	if err := client.Ping(ctx, nil); err != nil {
		t.Fatalf("local MongoDB unavailable: %v", err)
	}
	db := client.Database(integrationDatabaseName)
	adminID, ownCompany, otherCompany, ownJob, otherJob := primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID()
	studentID, appID := primitive.NewObjectID(), primitive.NewObjectID()
	email := "recruiter-" + primitive.NewObjectID().Hex() + "@example.test"
	newEmail := "recruiter-" + primitive.NewObjectID().Hex() + "@example.test"
	newStudentEmail := "student-" + primitive.NewObjectID().Hex() + "@example.test"
	newTPOEmail := "tpo-" + primitive.NewObjectID().Hex() + "@example.test"
	newCompany := "Company-" + primitive.NewObjectID().Hex()
	failedCompany := "Company-" + primitive.NewObjectID().Hex()
	adminDrivePosition := "Drive-" + primitive.NewObjectID().Hex()
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		for _, fixture := range []struct {
			collection string
			filter     bson.M
		}{
			{"users", bson.M{"$or": bson.A{bson.M{"_id": bson.M{"$in": bson.A{adminID, studentID}}}, bson.M{"email": bson.M{"$in": bson.A{email, newEmail, newStudentEmail, newTPOEmail}}}}}},
			{"applications", bson.M{"_id": appID}},
			{"audit_logs", bson.M{"actor_id": adminID}},
			{"companies", bson.M{"$or": bson.A{bson.M{"_id": bson.M{"$in": bson.A{ownCompany, otherCompany}}}, bson.M{"name": bson.M{"$in": bson.A{newCompany, failedCompany}}}}}},
			{"jobs", bson.M{"$or": bson.A{bson.M{"_id": bson.M{"$in": bson.A{ownJob, otherJob}}}, bson.M{"position": adminDrivePosition}}}},
		} {
			if _, err := db.Collection(fixture.collection).DeleteMany(cleanupCtx, fixture.filter); err != nil {
				t.Errorf("cleanup %s: %v", fixture.collection, err)
			}
		}
	})
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("users").InsertOne(ctx, bson.M{"_id": studentID, "role": "student", "firstName": "Real", "lastName": "Candidate", "department": "CSE", "cgpa": 8.5, "skills": bson.A{"Go"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("applications").InsertOne(ctx, bson.M{"_id": appID, "student_id": studentID, "job_id": ownJob, "status": "selected"}); err != nil {
		t.Fatal(err)
	}
	_, err = db.Collection("users").InsertOne(ctx, bson.M{"_id": adminID, "role": "admin", "email": "admin@example.test", "passwordHash": string(hash)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Collection("companies").InsertMany(ctx, []interface{}{bson.M{"_id": ownCompany, "name": "Own"}, bson.M{"_id": otherCompany, "name": "Other"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Collection("jobs").InsertMany(ctx, []interface{}{
		bson.M{"_id": ownJob, "position": "Own company job", "company_name": bson.M{"companyId": ownCompany, "name": "Own"}, "eligibility": bson.M{"min_cgpa": 6.0, "course": bson.A{"CSE"}}},
		bson.M{"_id": otherJob, "position": "Other company job", "company_name": bson.M{"companyId": otherCompany, "name": "Other"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	SetupRoutes(router, db)
	request := func(method, path, token string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	adminLogin := request(http.MethodPost, "/api/v1/auth/login", "", []byte(`{"email":"admin@example.test","password":"test-password"}`))
	if adminLogin.Code != http.StatusOK {
		t.Fatalf("admin login: %d %s", adminLogin.Code, adminLogin.Body.String())
	}
	var adminResult struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(adminLogin.Body.Bytes(), &adminResult); err != nil || adminResult.Token == "" {
		t.Fatalf("invalid admin login response: %v", err)
	}
	token := adminResult.Token
	adminStatus := request(http.MethodPut, "/api/v1/admin/drives/"+otherJob.Hex()+"/status", token, []byte(`{"status":"closed"}`))
	if adminStatus.Code != http.StatusOK {
		t.Fatalf("admin shared drive status: %d %s", adminStatus.Code, adminStatus.Body.String())
	}
	studentBody, _ := json.Marshal(map[string]interface{}{"firstName": "New", "lastName": "Student", "email": newStudentEmail, "department": "CSE", "cgpa": 8.2})
	studentCreate := request(http.MethodPost, "/api/v1/admin/student", token, studentBody)
	if studentCreate.Code != http.StatusOK {
		t.Fatalf("admin create student: %d %s", studentCreate.Code, studentCreate.Body.String())
	}
	tpoBody, _ := json.Marshal(map[string]string{"firstName": "Test", "lastName": "TPO", "email": newTPOEmail, "password": "test-password", "department": "CSE"})
	tpoCreate := request(http.MethodPost, "/api/v1/admin/tpo", token, tpoBody)
	if tpoCreate.Code != http.StatusCreated {
		t.Fatalf("admin create TPO: %d %s", tpoCreate.Code, tpoCreate.Body.String())
	}
	tpoLoginBody, _ := json.Marshal(map[string]string{"email": newTPOEmail, "password": "test-password"})
	tpoLogin := request(http.MethodPost, "/api/v1/auth/login", "", tpoLoginBody)
	if tpoLogin.Code != http.StatusOK {
		t.Fatalf("created TPO login: %d %s", tpoLogin.Code, tpoLogin.Body.String())
	}
	driveBody, _ := json.Marshal(map[string]interface{}{"position": adminDrivePosition, "description": "Synthetic drive", "location": "Test", "company_name": map[string]string{"name": "Own", "companyId": ownCompany.Hex()}, "application_deadline": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)})
	driveCreate := request(http.MethodPost, "/api/v1/admin/drives", token, driveBody)
	if driveCreate.Code != http.StatusCreated {
		t.Fatalf("admin create drive: %d %s", driveCreate.Code, driveCreate.Body.String())
	}
	for _, path := range []string{"/api/v1/admin/students", "/api/v1/admin/tpos", "/api/v1/admin/companies", "/api/v1/admin/drives", "/api/v1/admin/analytics/placements", "/api/v1/admin/analytics/companies", "/api/v1/admin/reports/export"} {
		response := request(http.MethodGet, path, token, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("admin %s: %d %s", path, response.Code, response.Body.String())
		}
	}
	announcement := request(http.MethodPost, "/api/v1/admin/announcements", token, []byte(`{"subject":"Test","message":"Synthetic announcement"}`))
	if announcement.Code != http.StatusOK {
		t.Fatalf("admin announcement: %d %s", announcement.Code, announcement.Body.String())
	}
	body, _ := json.Marshal(map[string]string{"firstName": "Test", "lastName": "Recruiter", "email": email, "password": "test-password"})
	onboard := request(http.MethodPost, "/api/v1/admin/company/"+ownCompany.Hex()+"/recruiter", token, body)
	if onboard.Code != 200 {
		t.Fatalf("onboard: %d %s", onboard.Code, onboard.Body.String())
	}
	var stored bson.M
	if err := db.Collection("users").FindOne(ctx, bson.M{"email": email}).Decode(&stored); err != nil {
		t.Fatal(err)
	}
	if _, found := stored["password"]; found {
		t.Fatal("plaintext recruiter password stored")
	}
	if _, err := db.Collection("users").Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "email", Value: 1}}, Options: options.Index().SetUnique(true).SetSparse(true)}); err != nil {
		t.Fatal(err)
	}
	createBody, _ := json.Marshal(map[string]interface{}{"name": newCompany, "industry": "Technology", "recruiters": []map[string]string{{"firstName": "New", "lastName": "Recruiter", "email": newEmail, "password": "test-password"}}})
	created := request(http.MethodPost, "/api/v1/admin/company", token, createBody)
	if created.Code != http.StatusOK {
		t.Fatalf("create company: %d %s", created.Code, created.Body.String())
	}
	var createdRecruiter bson.M
	if err := db.Collection("users").FindOne(ctx, bson.M{"email": newEmail}).Decode(&createdRecruiter); err != nil {
		t.Fatal(err)
	}
	if _, found := createdRecruiter["password"]; found {
		t.Fatal("created recruiter retained plaintext password")
	}
	failedBody, _ := json.Marshal(map[string]interface{}{"name": failedCompany, "industry": "Technology", "recruiters": []map[string]string{{"firstName": "Duplicate", "lastName": "Recruiter", "email": email, "password": "test-password"}}})
	failed := request(http.MethodPost, "/api/v1/admin/company", token, failedBody)
	if failed.Code != http.StatusInternalServerError {
		t.Fatalf("duplicate company transaction: %d %s", failed.Code, failed.Body.String())
	}
	count, err := db.Collection("companies").CountDocuments(ctx, bson.M{"name": failedCompany})
	if err != nil || count != 0 {
		t.Fatalf("failed company transaction left data: %d %v", count, err)
	}
	loginBody, _ := json.Marshal(map[string]string{"email": email, "password": "test-password"})
	login := request(http.MethodPost, "/api/v1/auth/login", "", loginBody)
	if login.Code != 200 {
		t.Fatalf("recruiter login: %d %s", login.Code, login.Body.String())
	}
	var loginResult struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &loginResult); err != nil || loginResult.Token == "" {
		t.Fatalf("invalid login response: %v", err)
	}
	drives := request(http.MethodGet, "/api/v1/rec/job-drives", loginResult.Token, nil)
	if drives.Code != 200 || !bytes.Contains(drives.Body.Bytes(), []byte("Own company job")) || bytes.Contains(drives.Body.Bytes(), []byte("Other company job")) {
		t.Fatalf("company drive scope: %d %s", drives.Code, drives.Body.String())
	}
	notifications := request(http.MethodGet, "/api/v1/rec/notifications", loginResult.Token, nil)
	if notifications.Code != http.StatusOK || !bytes.Contains(notifications.Body.Bytes(), []byte(`"count":0`)) {
		t.Fatalf("recruiter notifications: %d %s", notifications.Code, notifications.Body.String())
	}
	other := request(http.MethodGet, "/api/v1/rec/job-drives/"+otherJob.Hex(), loginResult.Token, nil)
	if other.Code != http.StatusNotFound {
		t.Fatalf("other company drive: %d %s", other.Code, other.Body.String())
	}
	download := request(http.MethodGet, "/api/v1/rec/resumes/download-all", loginResult.Token, nil)
	if download.Code != http.StatusOK || !bytes.Contains(download.Body.Bytes(), []byte("/api/v1/rec/resumes/download.zip")) {
		t.Fatalf("download metadata: %d %s", download.Code, download.Body.String())
	}
	archive := request(http.MethodGet, "/api/v1/rec/resumes/download.zip", loginResult.Token, nil)
	if archive.Code != http.StatusOK || !bytes.HasPrefix(archive.Body.Bytes(), []byte("PK")) {
		t.Fatalf("archive: %d", archive.Code)
	}
	statusPath := "/api/v1/rec/job-drives/" + ownJob.Hex() + "/students/status"
	unconfirmed, _ := json.Marshal([]map[string]string{{"id": studentID.Hex(), "status": "rejected"}})
	blocked := request(http.MethodPut, statusPath, loginResult.Token, unconfirmed)
	if blocked.Code != 200 || !bytes.Contains(blocked.Body.Bytes(), []byte(`"failedCount":1`)) {
		t.Fatalf("unconfirmed correction: %d %s", blocked.Code, blocked.Body.String())
	}
	confirmed, _ := json.Marshal(map[string]interface{}{"updates": []map[string]string{{"studentId": studentID.Hex(), "status": "rejected", "expectedStatus": "selected"}}, "confirmation": "CONFIRM", "reason": "Correction"})
	changed := request(http.MethodPut, statusPath, loginResult.Token, confirmed)
	if changed.Code != 200 || !bytes.Contains(changed.Body.Bytes(), []byte(`"successCount":1`)) {
		t.Fatalf("confirmed correction: %d %s", changed.Code, changed.Body.String())
	}
	var updated struct {
		Status      string `bson:"status"`
		Corrections []struct {
			From   string             `bson:"from"`
			To     string             `bson:"to"`
			Reason string             `bson:"reason"`
			Actor  primitive.ObjectID `bson:"actorId"`
		} `bson:"statusCorrections"`
	}
	if err := db.Collection("applications").FindOne(ctx, bson.M{"_id": appID}).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	if updated.Status != "rejected" || len(updated.Corrections) != 1 || updated.Corrections[0].From != "selected" || updated.Corrections[0].To != "rejected" || updated.Corrections[0].Reason != "Correction" || updated.Corrections[0].Actor != stored["_id"] {
		t.Fatalf("invalid correction audit: %+v", updated)
	}
	stale := request(http.MethodPut, statusPath, loginResult.Token, confirmed)
	if stale.Code != 200 || !bytes.Contains(stale.Body.Bytes(), []byte(`"failedCount":1`)) {
		t.Fatalf("stale correction: %d %s", stale.Code, stale.Body.String())
	}
	sameStatus, _ := json.Marshal(map[string]interface{}{"updates": []map[string]string{{"studentId": studentID.Hex(), "status": "rejected", "expectedStatus": "rejected"}}})
	unchanged := request(http.MethodPut, statusPath, loginResult.Token, sameStatus)
	if unchanged.Code != 200 || !bytes.Contains(unchanged.Body.Bytes(), []byte(`"successCount":1`)) || !bytes.Contains(unchanged.Body.Bytes(), []byte(`"notificationsSent":0`)) {
		t.Fatalf("idempotent status update: %d %s", unchanged.Code, unchanged.Body.String())
	}
	if _, err := db.Collection("applications").UpdateOne(ctx, bson.M{"_id": appID}, bson.M{"$set": bson.M{"status": "shortlisted"}}); err != nil {
		t.Fatal(err)
	}
	candidates := request(http.MethodGet, "/api/v1/rec/candidates", loginResult.Token, nil)
	if candidates.Code != 200 || !bytes.Contains(candidates.Body.Bytes(), []byte("Real Candidate")) || bytes.Contains(candidates.Body.Bytes(), []byte("Priya Sharma")) {
		t.Fatalf("candidate data: %d %s", candidates.Code, candidates.Body.String())
	}
	for _, update := range []struct{ path, body string }{
		{"/api/v1/admin/users/" + studentID.Hex(), `{"cgpa":9.1}`},
		{"/api/v1/admin/companies/" + ownCompany.Hex(), `{"name":"Renamed company"}`},
		{"/api/v1/admin/drives/" + ownJob.Hex(), `{"location":"New location","eligibility":{"min_cgpa":8}}`},
		{"/api/v1/admin/applications/" + appID.Hex(), `{"status":"selected","remarks":"Admin correction"}`},
	} {
		response := request(http.MethodPatch, update.path, token, []byte(update.body))
		if response.Code != http.StatusOK {
			t.Fatalf("admin update %s: %d %s", update.path, response.Code, response.Body.String())
		}
	}
	var renamed struct {
		Company struct {
			Name string `bson:"name"`
		} `bson:"company_name"`
	}
	if err := db.Collection("jobs").FindOne(ctx, bson.M{"_id": ownJob}).Decode(&renamed); err != nil || renamed.Company.Name != "Renamed company" {
		t.Fatalf("company name propagation: %+v %v", renamed, err)
	}
	count, err = db.Collection("jobs").CountDocuments(ctx, bson.M{"_id": ownJob, "eligibility.min_cgpa": 8, "eligibility.course": bson.A{"CSE"}})
	if err != nil || count != 1 {
		t.Fatalf("partial eligibility update lost fields: %d %v", count, err)
	}
	count, err = db.Collection("audit_logs").CountDocuments(ctx, bson.M{"actor_id": adminID})
	if err != nil || count != 5 {
		t.Fatalf("audit records: %d %v", count, err)
	}
	recruiterID, ok := stored["_id"].(primitive.ObjectID)
	if !ok {
		t.Fatal("recruiter id missing")
	}
	reset := request(http.MethodPatch, "/api/v1/admin/users/"+recruiterID.Hex(), token, []byte(`{"password":"new-test-password"}`))
	if reset.Code != http.StatusOK {
		t.Fatalf("password reset: %d %s", reset.Code, reset.Body.String())
	}
	staleCredential := request(http.MethodGet, "/api/v1/rec/job-drives", loginResult.Token, nil)
	if staleCredential.Code != http.StatusUnauthorized {
		t.Fatalf("stale credential token: %d %s", staleCredential.Code, staleCredential.Body.String())
	}
	newLoginBody, _ := json.Marshal(map[string]string{"email": email, "password": "new-test-password"})
	newLogin := request(http.MethodPost, "/api/v1/auth/login", "", newLoginBody)
	if newLogin.Code != http.StatusOK {
		t.Fatalf("login after password reset: %d %s", newLogin.Code, newLogin.Body.String())
	}
	if err := json.Unmarshal(newLogin.Body.Bytes(), &loginResult); err != nil || loginResult.Token == "" {
		t.Fatalf("invalid reset login response: %v", err)
	}
	activeCredential := request(http.MethodGet, "/api/v1/rec/job-drives", loginResult.Token, nil)
	if activeCredential.Code != http.StatusOK {
		t.Fatalf("new credential token: %d %s", activeCredential.Code, activeCredential.Body.String())
	}
	roleChange := request(http.MethodPatch, "/api/v1/admin/users/"+recruiterID.Hex(), token, []byte(`{"role":"tpo"}`))
	if roleChange.Code != http.StatusOK {
		t.Fatalf("role change: %d %s", roleChange.Code, roleChange.Body.String())
	}
	staleRole := request(http.MethodGet, "/api/v1/rec/job-drives", loginResult.Token, nil)
	if staleRole.Code != http.StatusUnauthorized {
		t.Fatalf("stale role token: %d %s", staleRole.Code, staleRole.Body.String())
	}
}
