package placement

import "go.mongodb.org/mongo-driver/bson"

// DepartmentDriveFilter includes drives explicitly open to a department and
// legacy drives with an absent, null or empty course list (unrestricted).
func DepartmentDriveFilter(department string) bson.M {
	return bson.M{"$or": bson.A{
		bson.M{"eligibility.course": department},
		bson.M{"eligibility.course": nil},
		bson.M{"eligibility.course": bson.M{"$size": 0}},
	}}
}
