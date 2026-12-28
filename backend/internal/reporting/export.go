// Package reporting owns department-scoped reporting and export formatting.
package reporting

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"backend/internal/placement"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

const maxRows = 10000

func Valid(kind, format string) bool {
	return (kind == "placement" || kind == "applications" || kind == "companies") && (format == "csv" || format == "pdf")
}

// Rows is the reporting module's MongoDB read adapter. It projects only the
// fields required by each report and enforces the TPO's department in the query.
func Rows(ctx context.Context, db *mongo.Database, department, kind string) ([][]string, error) {
	var collection *mongo.Collection
	var pipeline mongo.Pipeline
	var columns []string
	switch kind {
	case "placement":
		collection = db.Collection("users")
		columns = []string{"firstName", "lastName", "email", "department", "cgpa", "placedStatus"}
		pipeline = mongo.Pipeline{
			{{Key: "$match", Value: bson.M{"role": "student", "department": department}}},
			{{Key: "$project", Value: bson.M{"_id": 0, "firstName": 1, "lastName": 1, "email": 1, "department": 1, "cgpa": 1, "placedStatus": 1}}},
		}
	case "applications":
		collection = db.Collection("applications")
		columns = []string{"firstName", "lastName", "email", "position", "company", "status", "appliedOn"}
		pipeline = mongo.Pipeline{
			{{Key: "$lookup", Value: bson.M{"from": "users", "localField": "student_id", "foreignField": "_id", "as": "student"}}},
			{{Key: "$unwind", Value: "$student"}},
			{{Key: "$match", Value: bson.M{"student.role": "student", "student.department": department}}},
			{{Key: "$lookup", Value: bson.M{"from": "jobs", "localField": "job_id", "foreignField": "_id", "as": "job"}}},
			{{Key: "$unwind", Value: "$job"}},
			{{Key: "$project", Value: bson.M{"_id": 0, "firstName": "$student.firstName", "lastName": "$student.lastName", "email": "$student.email", "position": "$job.position", "company": "$job.company_name.name", "status": 1, "appliedOn": "$applied_on"}}},
		}
	case "companies":
		collection = db.Collection("jobs")
		columns = []string{"company", "position", "status", "location", "deadline"}
		pipeline = mongo.Pipeline{
			{{Key: "$match", Value: placement.DepartmentDriveFilter(department)}},
			{{Key: "$project", Value: bson.M{"_id": 0, "company": "$company_name.name", "position": 1, "status": 1, "location": 1, "deadline": "$application_deadline"}}},
		}
	default:
		return nil, fmt.Errorf("invalid report type")
	}
	pipeline = append(pipeline, bson.D{{Key: "$limit", Value: maxRows + 1}})
	cursor, err := collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	rows := [][]string{columns}
	for cursor.Next(ctx) {
		if len(rows) > maxRows {
			return nil, fmt.Errorf("report exceeds maximum of %d rows", maxRows)
		}
		var record bson.M
		if err := cursor.Decode(&record); err != nil {
			return nil, err
		}
		row := make([]string, len(columns))
		for i, key := range columns {
			row[i] = formatValue(record[key])
		}
		rows = append(rows, row)
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	return rows, nil
}

func formatValue(value interface{}) string {
	if value == nil {
		return ""
	}
	if t, ok := value.(time.Time); ok {
		return t.UTC().Format(time.RFC3339)
	}
	if t, ok := value.(primitive.DateTime); ok {
		return t.Time().UTC().Format(time.RFC3339)
	}
	return fmt.Sprint(value)
}

// CSV avoids spreadsheet formula execution while preserving ordinary data.
func CSV(rows [][]string) ([]byte, error) {
	var out bytes.Buffer
	writer := csv.NewWriter(&out)
	for _, row := range rows {
		clean := make([]string, len(row))
		for i, cell := range row {
			trimmed := strings.TrimLeft(cell, " \t\r\n")
			if strings.HasPrefix(cell, "\t") || strings.HasPrefix(cell, "\r") || strings.HasPrefix(cell, "\n") || (len(trimmed) > 0 && strings.ContainsRune("=+-@", rune(trimmed[0]))) {
				cell = "'" + cell
			}
			clean[i] = cell
		}
		if err := writer.Write(clean); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// PDF emits a paginated, text-only PDF using the built-in Helvetica font.
// Unsupported Unicode is replaced with '?' rather than generating invalid PDF.
func PDF(title string, rows [][]string) []byte {
	lines := []string{title, ""}
	for _, row := range rows {
		text := []rune(strings.Join(row, " | "))
		if len(text) == 0 {
			lines = append(lines, "")
			continue
		}
		for len(text) > 0 {
			n := 100
			if len(text) < n {
				n = len(text)
			}
			lines = append(lines, string(text[:n]))
			text = text[n:]
		}
	}
	const pageSize = 50
	pages := (len(lines) + pageSize - 1) / pageSize
	objects := make([]string, 3+pages*2)
	objects[0] = "<< /Type /Catalog /Pages 2 0 R >>"
	kids := make([]string, pages)
	for i := range kids {
		kids[i] = fmt.Sprintf("%d 0 R", 4+i*2)
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", pages, strings.Join(kids, " "))
	objects[2] = "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"
	for i := 0; i < pages; i++ {
		var content strings.Builder
		content.WriteString("BT /F1 9 Tf 36 805 Td 14 TL\n")
		end := (i + 1) * pageSize
		if end > len(lines) {
			end = len(lines)
		}
		for _, line := range lines[i*pageSize : end] {
			var safe strings.Builder
			for _, r := range line {
				if r < 32 || r > 126 {
					r = '?'
				}
				if r == '(' || r == ')' || r == '\\' {
					safe.WriteByte('\\')
				}
				safe.WriteRune(r)
			}
			content.WriteString("(")
			content.WriteString(safe.String())
			content.WriteString(") Tj T*\n")
		}
		content.WriteString("ET\n")
		stream := content.String()
		objects[3+i*2] = fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", 5+i*2)
		objects[4+i*2] = fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream)
	}
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, obj := range objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		out.WriteString(fmt.Sprintf("%010d 00000 n \n", offset))
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %s /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", strconv.Itoa(len(objects)+1), xref)
	return out.Bytes()
}
