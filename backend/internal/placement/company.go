package placement

import (
	"backend/models"
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"golang.org/x/crypto/bcrypt"
)

type CompanyServiceImpl struct {
	companyCollection *mongo.Collection
	userCollection    *mongo.Collection
}

func NewCompanyService(db *mongo.Database) *CompanyServiceImpl {
	return &CompanyServiceImpl{
		companyCollection: db.Collection("companies"),
		userCollection:    db.Collection("users"),
	}

}

func (cs *CompanyServiceImpl) GetAllCompanies(parent context.Context) ([]*models.Company, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	cursor, err := cs.companyCollection.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var companies []*models.Company
	if err = cursor.All(ctx, &companies); err != nil {
		return nil, err
	}

	return companies, nil
}

// CreateCompanyWithRecruiters commits the company and its recruiter accounts
// together; hashing happens before the transaction and never stores plaintext.
func (cs *CompanyServiceImpl) CreateCompanyWithRecruiters(ctx context.Context, company *models.Company, recruiters []map[string]interface{}) (primitive.ObjectID, error) {
	company.ID = primitive.NewObjectID()
	docs := make([]interface{}, 0, len(recruiters))
	for _, recruiter := range recruiters {
		doc, err := recruiterDocument(company.ID, recruiter)
		if err != nil {
			return primitive.NilObjectID, err
		}
		docs = append(docs, doc)
	}
	if len(docs) == 0 {
		return primitive.NilObjectID, fmt.Errorf("at least one recruiter required")
	}
	session, err := cs.companyCollection.Database().Client().StartSession()
	if err != nil {
		return primitive.NilObjectID, err
	}
	defer session.EndSession(ctx)
	_, err = session.WithTransaction(ctx, func(tx mongo.SessionContext) (interface{}, error) {
		if _, err := cs.companyCollection.InsertOne(tx, company); err != nil {
			return nil, err
		}
		if _, err := cs.userCollection.InsertMany(tx, docs); err != nil {
			return nil, err
		}
		return nil, nil
	})
	if err != nil {
		return primitive.NilObjectID, err
	}
	return company.ID, nil
}

func recruiterDocument(companyID primitive.ObjectID, recruiter map[string]interface{}) (map[string]interface{}, error) {
	password, ok := recruiter["password"].(string)
	if !ok || len(password) < 6 {
		return nil, fmt.Errorf("recruiter password must be at least 6 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("could not secure recruiter password")
	}
	doc := make(map[string]interface{}, len(recruiter)+1)
	for key, value := range recruiter {
		if key != "password" {
			doc[key] = value
		}
	}
	doc["passwordHash"] = string(hash)
	doc["companyId"] = companyID
	doc["role"] = "rec"
	return doc, nil
}

func (cs *CompanyServiceImpl) AddRecruiterToCompany(ctx context.Context, companyID primitive.ObjectID, recruiter map[string]interface{}) error {
	doc, err := recruiterDocument(companyID, recruiter)
	if err != nil {
		return err
	}
	if err := cs.companyCollection.FindOne(ctx, bson.M{"_id": companyID}).Err(); err != nil {
		return err
	}
	_, err = cs.userCollection.InsertOne(ctx, doc)
	return err
}
