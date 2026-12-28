# Campus Placement Management System (CampusNest)

A comprehensive full-stack placement management system designed for colleges to streamline the recruitment process. The system facilitates communication between students, TPO (Training and Placement Officers), administrators, and recruiters through multiple client interfaces with AI-powered resume analysis.

---

## 📋 Table of Contents
- [Architecture Overview](#-architecture-overview)
- [Technology Stack](#-technology-stack)
- [System Components](#-system-components)
- [Data Models](#-data-models)
- [API Architecture](#-api-architecture)
- [Authentication & Authorization](#-authentication--authorization)
- [Deployment](#-deployment)
- [Quick Start](#-quick-start)
- [User Credentials](#-sample-user-credentials)

---

## 🏗️ Architecture Overview

CampusNest follows a **microservices-oriented architecture** with three main components:

```
┌─────────────────────────────────────────────────────────────┐
│                        CLIENTS                               │
├──────────────┬──────────────┬──────────────┬────────────────┤
│   Flutter    │   Next.js    │   Mobile     │   Web Browser  │
│   Mobile App │   Web App    │   Devices    │   (Desktop)    │
└──────┬───────┴──────┬───────┴──────┬───────┴────────┬───────┘
       │              │              │                │
       └──────────────┼──────────────┼────────────────┘
                      │              │
       ┌──────────────▼──────────────▼───────────────┐
       │         API GATEWAY / LOAD BALANCER         │
       └──────────────┬──────────────┬───────────────┘
                      │              │
       ┌──────────────▼────────┐    ┌▼────────────────────────┐
       │   Go Backend Service  │    │  ML/AI Service (Flask)  │
       │   (Gin Framework)     │    │  (Python)               │
       │   Port: 8080          │    │  Port: 5000             │
       │                       │    │                         │
       │  ├─ Auth Service      │    │  ├─ Resume Parser      │
       │  ├─ Student Service   │    │  ├─ ATS Score Analysis │
       │  ├─ TPO Service       │    │  └─ Groq AI Integration│
       │  ├─ Job Service       │    │                         │
       │  ├─ Company Service   │    │                         │
       │  ├─ Dashboard Service │    │                         │
       │  └─ Admin Service     │    │                         │
       └───────────┬───────────┘    └────────┬────────────────┘
                   │                         │
                   └─────────┬───────────────┘
                             │
                   ┌─────────▼──────────┐
                   │   MongoDB Atlas    │
                   │   (Cloud Database) │
                   │                    │
                   │  Collections:      │
                   │  ├─ users          │
                   │  ├─ jobs           │
                   │  ├─ applications   │
                   │  ├─ companies      │
                   │  └─ resumes        │
                   └────────────────────┘
```

### Key Architectural Principles
- **Separation of Concerns**: Backend, ML, and frontend are decoupled
- **Role-Based Access Control (RBAC)**: Four distinct user roles with specific permissions
- **RESTful API Design**: Standardized endpoints following REST conventions
- **Stateless Authentication**: JWT tokens for secure, scalable authentication
- **Cloud-Native**: Deployed on Render with MongoDB Atlas for high availability

---

## 🔧 Technology Stack

### Backend Service (Go)
| Component | Technology | Version | Purpose |
|-----------|------------|---------|---------|
| **Runtime** | Go | 1.23.0 | High-performance backend language |
| **Web Framework** | Gin | 1.10.1 | HTTP web framework with routing |
| **Database Driver** | mongo-driver | 1.17.4 | MongoDB official Go driver |
| **Authentication** | JWT | 5.2.3 | JSON Web Token authentication |
| **CORS** | gin-contrib/cors | 1.7.6 | Cross-origin resource sharing |
| **Password Hashing** | bcrypt | - | Secure password encryption |
| **Config Management** | godotenv | 1.5.1 | Environment variable loading |

### ML Service (Python)
| Component | Technology | Version | Purpose |
|-----------|------------|---------|---------|
| **Runtime** | Python | 3.x | ML and data processing |
| **Web Framework** | Flask | 3.1.2 | Lightweight API server |
| **CORS** | flask-cors | 6.0.1 | Cross-origin support |
| **AI/LLM** | Groq | 0.32.0 | LLM API for resume parsing |
| **PDF Processing** | PyMuPDF | 1.26.5 | PDF text extraction |
| **Database** | pymongo | 4.15.3 | MongoDB Python driver |
| **Production Server** | gunicorn | 23.0.0 | WSGI HTTP server |

### Frontend - Flutter Mobile App
| Component | Technology | Version | Purpose |
|-----------|------------|---------|---------|
| **Framework** | Flutter | 3.8.1+ | Cross-platform mobile UI |
| **Language** | Dart | 3.8.1+ | App development language |
| **HTTP Client** | http | 0.13.5 | REST API communication |
| **HTTP Client** | dio | 5.7.0 | Advanced HTTP client |
| **State Management** | shared_preferences | 2.2.2 | Local data persistence |
| **UI Components** | google_fonts | 4.0.4 | Typography |
| **File Handling** | file_picker | 8.0.6 | Resume upload functionality |
| **Markdown** | flutter_markdown | 0.7.1 | Rich text rendering |
| **URL Launcher** | url_launcher | 6.2.0 | External links |

### Frontend - Next.js Web App
| Component | Technology | Version | Purpose |
|-----------|------------|---------|---------|
| **Framework** | Next.js | 15.2.3 | React-based web framework |
| **Runtime** | Node.js | 20+ | JavaScript runtime |
| **Language** | TypeScript | 5.x | Type-safe development |
| **UI Framework** | React | 19.0.0 | Component-based UI |
| **Styling** | Tailwind CSS | 4.x | Utility-first CSS |
| **Charts** | Recharts | 3.3.0 | Data visualization |
| **Icons** | Lucide React | 0.548.0 | Icon library |
| **PDF Generation** | jsPDF | 3.0.3 | Report generation |
| **Notifications** | react-hot-toast | 2.6.0 | Toast notifications |
| **Date Handling** | date-fns | 4.1.0 | Date utilities |

### Database
| Component | Technology | Details |
|-----------|------------|---------|
| **Database** | MongoDB Atlas | Cloud-hosted NoSQL database |
| **Collections** | 5 main collections | users, jobs, applications, companies, resumes |
| **Connection Pooling** | 50 max / 10 min | Optimized for concurrent requests |

### Deployment & Infrastructure
| Component | Technology | Region | Plan |
|-----------|------------|--------|------|
| **Backend** | Render | Oregon | Free |
| **ML Service** | Render | Virginia | Free |
| **Database** | MongoDB Atlas | Multi-region | Shared |
| **Backend URL** | https://campusnest-backend-lkue.onrender.com | - | - |

---

## 🧩 System Components

### 1. Go Backend Service (`/backend`)

The core REST API server handling all business logic and data operations.

#### Directory Structure
```
backend/
├── main.go                    # Application entry point
├── config/
│   └── db.config.go          # MongoDB connection setup
├── models/
│   ├── user.go               # User data model
│   ├── job.go                # Job posting model
│   ├── application.go        # Application model
│   ├── companies.go          # Company model
│   └── resume.go             # Resume metadata model
├── controllers/              # HTTP request handlers
│   ├── auth_controller.go    # Login, profile retrieval
│   ├── student_controller.go # Student-specific operations
│   ├── tpo_controller.go     # TPO-specific operations
│   ├── admin_controller.go   # Admin operations
│   ├── job_controller.go     # Job management
│   ├── company_controller.go # Company management
│   └── dashboard_controller.go # Analytics & dashboards
├── services/                 # Business logic layer
│   ├── auth_service.go
│   ├── student_service.go
│   ├── tpo_service.go
│   ├── job_service.go
│   ├── dashboard_service.go
│   ├── company_service.go
│   ├── admin_service.go
│   ├── user_service.go
│   ├── interfaces.go         # Service interfaces
│   └── service_manager.go    # Service dependency injection
├── middleware/
│   └── auth_middleware.go    # JWT verification & RBAC
├── routes/
│   └── routes.go            # API route definitions
└── uploads/                 # File upload directory
```

#### Key Features
- **Service-Oriented Architecture**: Clear separation between controllers, services, and models
- **Middleware Pipeline**: CORS, authentication, and authorization
- **Connection Pooling**: Optimized MongoDB connections (10-50 connections)
- **Role-Based Routing**: Separate route groups for each user role
- **Error Handling**: Consistent error responses across all endpoints

#### Service Layer Pattern
```go
// Service Manager for dependency injection
type ServiceManager struct {
    AuthService      AuthService
    UserService      UserService
    StudentService   StudentService
    TPOService       TPOService
    JobService       JobService
    DashboardService DashboardService
    CompanyService   CompanyService
}
```

### 2. ML/AI Service (`/ML`)

Python-based Flask API for intelligent resume processing using Groq's LLM.

#### Directory Structure
```
ML/
├── main.py                    # Flask application entry
├── requirements.txt           # Python dependencies
├── models/
│   ├── resume.py             # Resume parsing with Groq AI
│   ├── resume_score.py       # ATS scoring algorithm
│   └── resume.ipynb          # Jupyter notebook for testing
└── README.md
```

#### Key Features
- **AI-Powered Resume Parsing**: Extracts structured data from PDF resumes
  - Personal information (name, email, phone)
  - Education history
  - Work experience
  - Skills extraction
  - Projects and achievements
  
- **ATS Score Analysis**: Evaluates resume quality (0-100)
  - Formatting assessment
  - Keyword density
  - Section completeness
  - Actionable improvement suggestions
  - Missing keywords identification

- **PDF Processing**: Uses PyMuPDF (fitz) for reliable text extraction

- **Groq Integration**: Leverages fast LLM inference for:
  - Natural language understanding
  - Entity extraction
  - Structured data generation

#### API Endpoints
```python
POST /resume              # Parse and store resume
  Body: {
    "resume": "url",
    "userId": "objectId",
    "resume_name": "string"
  }
  Response: Parsed resume data + MongoDB document ID

GET /                     # Health check
```

#### Resume Parsing Flow
```
PDF Upload → PyMuPDF Text Extraction → Groq LLM Processing 
→ JSON Structured Data → MongoDB Storage → User Profile Update
```

### 3. Flutter Mobile Application (`/frontend`)

Cross-platform mobile app for students, TPOs, recruiters, and admins.

#### Directory Structure
```
frontend/lib/
├── main.dart                  # App entry + splash screen
├── custom_pallete.dart        # Theme colors
├── custom_header.dart         # Reusable header widget
├── loader.dart                # Loading indicators
├── toast.dart                 # Toast notifications
├── jobservice.dart            # Job API service
├── notifications.dart         # Notification handling
├── create_notifications.dart  # Notification creation
├── chatbot.dart              # AI chatbot integration
├── screens/
│   └── login_screen.dart     # Universal login page
├── student_screens/          # Student-specific UI
│   ├── stud_dash.dart        # Student dashboard
│   ├── jobs_screen.dart      # Browse jobs
│   ├── jobdeets_screen.dart  # Job details
│   ├── applications.dart     # My applications
│   ├── application_preview.dart
│   ├── resume.dart           # Resume management
│   ├── resume_preview.dart
│   ├── profile_screen.dart
│   └── pdf_view.dart
├── tpo_screens/              # TPO-specific UI
│   ├── tpo_dash.dart         # TPO dashboard
│   ├── create_drive.dart     # Create placement drives
│   ├── jobs_mng_screen.dart  # Manage job postings
│   ├── stud_list_screen.dart # View students
│   ├── app_screen.dart       # Applications overview
│   └── tpoProfile.dart
├── admin/                    # Admin-specific UI
│   ├── admin_dash.dart       # Admin dashboard
│   ├── student_mng.dart      # Student management
│   ├── companies.dart        # Company management
│   ├── recruiters.dart       # Recruiter management
│   ├── onboard.dart          # Onboarding screens
│   └── admin_profile.dart
└── recruiter_screens/        # Recruiter-specific UI
    ├── recruiter_dash.dart   # Recruiter dashboard
    ├── recruiter_drives.dart # View job drives
    ├── job_drive_details.dart # Drive details
    ├── recruiter_appl.dart   # Application reviews
    └── recruiter_profile.dart
```

#### Key Features
- **Role-Based Navigation**: Automatic routing based on user role after login
- **Persistent Authentication**: Shared preferences for token storage
- **Splash Screen**: Animated branding with auto-login check
- **Material Design**: Consistent UI with custom color palette
- **File Upload**: Native file picker for resume uploads
- **Markdown Support**: Rich text rendering for job descriptions
- **Responsive Design**: Adapts to various screen sizes

#### User Flows
1. **Student**: Login → Dashboard → Browse Jobs → Apply → Track Applications → Upload Resume
2. **TPO**: Login → Dashboard → Create Drives → Manage Jobs → View Analytics → Send Notifications
3. **Admin**: Login → Dashboard → Manage Students/TPOs/Companies → System Analytics
4. **Recruiter**: Login → Dashboard → View Candidates → Review Applications → Download Resumes

### 4. Next.js Web Application (`/web`)

Modern web interface for admin and recruiter operations with advanced analytics.

#### Directory Structure
```
web/src/app/
├── page.tsx                  # Landing page
├── layout.tsx                # Root layout
├── globals.css               # Global styles
├── login/                    # Login page
├── admin/                    # Admin portal
│   ├── layout.tsx
│   ├── dashboard/            # Admin dashboard
│   ├── students/             # Student management
│   ├── tpos/                 # TPO management
│   ├── companies/            # Company management
│   ├── drives/               # Drive management
│   ├── announcements/        # Announcements
│   └── report/               # Reporting & analytics
└── api/
    └── logout/               # Logout API route
```

#### Key Features
- **Server-Side Rendering (SSR)**: Fast initial page loads with Next.js 15
- **TypeScript**: Type-safe development
- **TailwindCSS**: Responsive utility-first styling
- **Interactive Charts**: Recharts for placement analytics
- **PDF Export**: Generate reports with jsPDF
- **Toast Notifications**: Real-time feedback with react-hot-toast
- **Modern UI/UX**: Lucide icons and clean interfaces

#### Admin Features
- Dashboard with system-wide statistics
- Bulk student onboarding via CSV
- Company and recruiter management
- Job drive creation and monitoring
- Placement analytics and reports
- System-wide announcements

---

## 📊 Data Models

### User Model
```go
type User struct {
    ID              ObjectID      // MongoDB unique identifier
    FirstName       string
    LastName        string
    Email           string        // Unique, used for login
    PasswordHash    string        // bcrypt hashed password
    Role            string        // "student" | "tpo" | "admin" | "rec"
    CreatedAt       time.Time
    UpdatedAt       time.Time
    
    // Optional fields (role-specific)
    Gender          *string
    Department      *string       // For students and TPOs
    PlacementStatus *string       // For students: "Placed" | "Unplaced"
    RollNumber      *string       // For students
    CGPA            *float64      // For students
    ActiveResumeID  []ObjectID    // For students: array of resume IDs
    Skills          []string      // For students
    Notifications   []Notification
    Qualifications  []Qualification
    CompanyID       *ObjectID     // For recruiters
}

type Notification struct {
    ID        ObjectID
    Subject   string
    Message   string
    IsRead    bool
    CreatedAt time.Time
}

type Qualification struct {
    Title       string
    Description string
}
```

### Job Model
```go
type Job struct {
    ID                  ObjectID
    CompanyName         EmbeddedCompany
    Position            string
    Description         string
    PostedBy            ObjectID      // TPO or Admin ID
    CreatedAt           time.Time
    Eligibility         Eligibility
    SalaryRange         string
    ApplicationDeadline time.Time
    Location            string
    Status              string        // "open" | "closed" | "draft"
}

type Eligibility struct {
    MinCGPA        float64
    Course         []string      // ["CSE", "IT", "ECE"]
    Skills         []string
    Batch          []int
    GraduationYear int
    MaxBacklogs    int
}

type EmbeddedCompany struct {
    CompanyID ObjectID
    Name      string
}
```

### Application Model
```go
type Application struct {
    ID        ObjectID
    JobID     ObjectID
    StudentID ObjectID
    ResumeID  ObjectID
    Status    string        // "pending" | "shortlisted" | "rejected" | "accepted"
    AppliedOn time.Time
    UpdatedOn time.Time
    Remarks   string        // Recruiter feedback
}
```

### Company Model
```go
type Company struct {
    ID          ObjectID
    Name        string
    Website     string
    Industry    string
    Description string
}
```

### Resume Model (MongoDB)
```javascript
{
  "_id": ObjectId,
  "student_id": ObjectId,
  "file_url": String,           // Cloud storage URL
  "resume_name": String,
  "uploaded_at": ISODate,
  "parsed_data": {
    "name": String,
    "email": String,
    "phone": String,
    "skills": [String],
    "education": [Object],
    "experience": [Object],
    "projects": [Object]
  }
}
```

---

## 🔌 API Architecture

### Base URLs
- **Production Backend**: `https://campusnest-backend-lkue.onrender.com/api/v1`
- **ML Service**: `https://campusnest-ml-api.onrender.com`
- **Local Backend**: `http://localhost:8080/api/v1`
- **Local ML**: `http://localhost:5000`

### API Route Structure

#### Public Routes (No Auth Required)
```
POST /api/v1/auth/login
  Body: { "email": string, "password": string }
  Response: { "token": string, "user": User, "role": string }

GET /health
  Response: { "status": "ok", "message": string }
```

#### Student Routes
```
GET    /api/v1/student/jobs                          # List all available jobs
GET    /api/v1/student/jobs/:jobId                   # Get job details
POST   /api/v1/student/jobs/:jobId/apply             # Apply for job
GET    /api/v1/student/applications                  # My applications
GET    /api/v1/student/applications/:applicationId   # Application details
GET    /api/v1/student/notifications                 # My notifications
```

#### TPO Routes
```
GET    /api/v1/tpo/analytics                         # Dashboard analytics
GET    /api/v1/tpo/companies                         # List companies
POST   /api/v1/tpo/drives                            # Create job drive
GET    /api/v1/tpo/drives                            # List all drives
GET    /api/v1/tpo/drives/:driveId                   # Drive details
GET    /api/v1/tpo/drives/:driveId/applications      # Drive applications
PUT    /api/v1/tpo/drives/:driveId/status            # Update drive status
GET    /api/v1/tpo/analytics/company-placements      # Company-wise stats
GET    /api/v1/tpo/analytics/salary                  # Salary distribution
GET    /api/v1/tpo/analytics/trends                  # Placement trends
GET    /api/v1/tpo/reports/export                    # Export report
POST   /api/v1/tpo/notifications                     # Send notification
POST   /api/v1/tpo/notifications/preview             # Preview notification
GET    /api/v1/tpo/notifications                     # Notification history
GET    /api/v1/tpo/students/search                   # Search students
GET    /api/v1/tpo/students                          # Students in dept
```

#### Recruiter Routes
```
GET    /api/v1/rec/candidates                        # View candidates
GET    /api/v1/rec/resumes/download-all              # Bulk resume download
GET    /api/v1/rec/job-drives                        # Company job drives
GET    /api/v1/rec/job-drives/:jobId                 # Job drive details
GET    /api/v1/rec/job-drives/:jobId/students/:studentId  # Student details
PUT    /api/v1/rec/job-drives/:jobId/students/status # Update application
GET    /api/v1/rec/notifications                     # Recruiter notifications
GET    /api/v1/rec/stats                             # Recruiter statistics
```

#### Admin Routes
```
GET    /api/v1/admin/students                        # List all students
POST   /api/v1/admin/student                         # Add single student
POST   /api/v1/admin/students/upload-csv             # Bulk student upload
GET    /api/v1/admin/tpos                            # List all TPOs
POST   /api/v1/admin/tpo                             # Add TPO
GET    /api/v1/admin/companies                       # List companies
POST   /api/v1/admin/company                         # Add company + recruiters
POST   /api/v1/admin/company/:id/recruiter           # Add recruiter to company
POST   /api/v1/admin/announcements                   # Send announcement
GET    /api/v1/admin/analytics/placements            # Placement statistics
GET    /api/v1/admin/analytics/companies             # Company analytics
POST   /api/v1/admin/drives                          # Create job drive
GET    /api/v1/admin/drives                          # List drives
GET    /api/v1/admin/drives/:driveId                 # Drive details
```

#### Protected Routes (All Authenticated Users)
```
GET    /api/v1/profile/:role                         # Get profile by role
GET    /api/v1/dashboard/:role                       # Role-specific dashboard
PUT    /api/v1/profile/:role                         # Update skills/profile
```

#### ML Service Routes
```
POST   /resume                                        # Parse and analyze resume
  Body: { "resume": url, "userId": ObjectId, "resume_name": string }
  Response: { "parsed_data": Object, "resume_id": ObjectId }

GET    /                                              # Health check
```

### Request/Response Format

#### Authentication Header
```
Authorization: Bearer <JWT_TOKEN>
```

#### Standard Error Response
```json
{
  "error": "Error message",
  "details": "Detailed error information"
}
```

#### Success Response Pattern
```json
{
  "success": true,
  "data": { ... },
  "message": "Operation successful"
}
```

---

## 🔐 Authentication & Authorization

### JWT Token Structure
```javascript
{
  "userId": "ObjectId",      // User's MongoDB _id
  "email": "user@example.com",
  "role": "student",         // "student" | "tpo" | "admin" | "rec"
  "exp": 1234567890          // Expiration timestamp
}
```

### Authentication Flow
```
1. User enters email/password
2. Backend validates credentials (bcrypt comparison)
3. Backend generates JWT token with user info
4. Client stores token (SharedPreferences/localStorage)
5. Client sends token in Authorization header for all requests
6. Middleware validates token and extracts user info
7. Middleware checks if user role is authorized for endpoint
8. Request proceeds to controller or returns 401/403
```

### Role-Based Access Control (RBAC)

| Role | Access Level | Key Permissions |
|------|--------------|-----------------|
| **Student** | Limited | View jobs, apply, track applications, upload resume |
| **TPO** | Department | Create drives, view dept students, analytics, notifications |
| **Admin** | System-wide | All CRUD operations, user management, system analytics |
| **Recruiter** | Company | View candidates for company jobs, update application status |

### Middleware Implementation
```go
func AuthMiddleware(allowedRoles ...string) gin.HandlerFunc {
    // 1. Extract token from Authorization header
    // 2. Verify JWT signature
    // 3. Extract user role from token claims
    // 4. Check if role is in allowedRoles
    // 5. Inject userId and role into context
    // 6. Continue to next handler or abort with 401/403
}
```

### Password Security
- **Hashing Algorithm**: bcrypt (work factor: default)
- **Storage**: Only password hashes stored in database
- **Transmission**: HTTPS for all API calls (in production)

---

## 🚀 Deployment

### Backend Deployment (Render)
```yaml
Service Type: Web Service
Environment: Go 1.23
Build Command: cd backend && go build -v -o ../server .
Start Command: ./server
Health Check: /health
Environment Variables:
  - MONGO_URI (runtime)
  - JWT_SECRET (runtime)
  - GIN_MODE=release
```

### ML Service Deployment (Render)
```yaml
Service Type: Web Service
Environment: Python 3.x
Build Command: cd ML && pip install -r requirements.txt
Start Command: cd ML && gunicorn main:app
Health Check: /
Environment Variables:
  - MONGO_URI (runtime)
  - GROQ_API_KEY (runtime)
```

### Database (MongoDB Atlas)
- **Cluster**: Shared (M0)
- **Region**: Multi-region replication
- **Connections**: IP whitelist + database user authentication
- **Backup**: Automatic daily backups

### CI/CD Pipeline
- **Git Integration**: Automatic deployments on push to master
- **Health Checks**: Services monitored every 30 seconds
- **Auto-restart**: Failed health checks trigger service restart
- **Logs**: Centralized logging in Render dashboard

---

## 🛠️ Quick Start

---

## 🚀 Quick Start

### Prerequisites
- **Flutter SDK**: 3.8.1+ / Dart SDK 3.8.1+
- **Node.js**: 20+ & npm
- **Go**: 1.23+ (for local backend development)
- **Python**: 3.x (for local ML service)
- **MongoDB**: Atlas account or local instance
- **Git**: Version control

---

## 📱 Running the Flutter Mobile App

### 1. Clone Repository
```bash
git clone https://github.com/D-Justin-Dsouza/DBMS_Project.git
cd DBMS_Project
```

### 2. Install Dependencies
```bash
cd frontend
flutter pub get
```

### 3. Run the App

**Android Emulator:**
```bash
flutter emulators --launch <emulator_id>
flutter run
```

**iOS Simulator (macOS only):**
```bash
open -a Simulator
flutter run
```

**Chrome (Web):**
```bash
flutter run -d chrome
```

**Physical Device:**
```bash
# Enable USB debugging on device
flutter devices
flutter run -d <device_id>
```

---

## 🌐 Running the Next.js Web App

### 1. Navigate to Web Directory
```bash
cd web
```

### 2. Install Dependencies
```bash
npm install
```

### 3. Run Development Server
```bash
npm run dev
```

Access at: **http://localhost:3000**

### 4. Build for Production
```bash
npm run build
npm start
```

---

## 🖥️ Running the Go Backend Locally

### 1. Navigate to Backend Directory
```bash
cd backend
```

### 2. Create `.env` File
```env
MONGO_URI=mongodb+srv://username:password@cluster.mongodb.net/campusNestDB
JWT_SECRET=your-super-secret-jwt-key-change-this
PORT=8080
GIN_MODE=debug
```

### 3. Install Dependencies
```bash
go mod download
```

### 4. Run Server
```bash
go run main.go
```

Server runs at: **http://localhost:8080**

### 5. Test Health Endpoint
```bash
curl http://localhost:8080/health
```

---

## 🤖 Running the ML Service Locally

### 1. Navigate to ML Directory
```bash
cd ML
```

### 2. Create Virtual Environment (Recommended)
```bash
python -m venv venv
source venv/bin/activate  # On Windows: venv\Scripts\activate
```

### 3. Install Dependencies
```bash
pip install -r requirements.txt
```

### 4. Create `.env` File
```env
MONGO_URI=mongodb+srv://username:password@cluster.mongodb.net/campusNestDB
GROQ_API_KEY=your-groq-api-key-here
```

### 5. Run Flask Server
```bash
python main.py
```

For production with gunicorn:
```bash
gunicorn main:app --bind 0.0.0.0:5000
```

Server runs at: **http://localhost:5000**

---

## 🔧 Development Setup

### Environment Variables Summary

**Backend (.env)**
```env
MONGO_URI=<MongoDB connection string>
JWT_SECRET=<Secret key for JWT>
PORT=8080
GIN_MODE=debug
```

**ML Service (.env)**
```env
MONGO_URI=<MongoDB connection string>
GROQ_API_KEY=<Groq API key for LLM>
```

**Frontend**
No environment file needed. Update API base URL in code if not using production backend.

**Web App**
Configure API endpoints in Next.js config if needed.

### Database Setup (MongoDB Atlas)

1. **Create Account**: https://www.mongodb.com/cloud/atlas
2. **Create Cluster**: Choose free tier (M0)
3. **Database Access**: Create database user with password
4. **Network Access**: Add IP address (0.0.0.0/0 for all)
5. **Get Connection String**: 
   ```
   mongodb+srv://username:password@cluster.mongodb.net/campusNestDB
   ```
6. **Create Database**: `campusNestDB`
7. **Collections**: Will be auto-created on first use
   - users
   - jobs
   - applications
   - companies
   - resumes

---

## 👥 Sample User Credentials

Test the system with these pre-configured accounts:

### 🔧 Admin Login
```
Email: teslin.j@admin.com
Password: password123
```
**Access Rights:**
- Full system control and configuration
- User management (Students, TPOs, Recruiters)
- Company and recruiter onboarding
- System-wide analytics and reports
- Job drive creation and management
- Bulk student upload via CSV
- System-wide announcements

### 👔 TPO (Training & Placement Officer) Login
```
Email: frank.w@tpo.com
Password: password123
```
**Access Rights:**
- Department-wise student management
- Create and manage job drives
- View and manage applications for department
- Department placement analytics
- Send notifications to students
- View company information
- Generate placement reports

### 🎓 Student Login
```
Email: bob.w@student.com
Password: password123
```
**Access Rights:**
- Browse available job openings
- Apply for eligible jobs
- Upload and manage resumes
- Track application status
- View notifications from TPO/Admin
- Update profile and skills
- View application history

### 🏢 Recruiter Login
```
Email: karen.h@innovateinc.com
Password: recruiter123
```
**Access Rights:**
- View candidates for company jobs
- Filter and shortlist students
- Update application status
- Download student resumes (bulk)
- View student profiles and qualifications
- Manage job-specific applications
- View recruiter dashboard statistics

---

## 🎯 Key Features by Role

### Student Features
- ✅ Job Discovery & Filtering
- ✅ One-Click Job Applications
- ✅ Resume Upload with AI Parsing
- ✅ Application Status Tracking
- ✅ Real-time Notifications
- ✅ Profile Management
- ✅ Skills Management
- ✅ PDF Resume Viewer

### TPO Features
- ✅ Department Dashboard with Analytics
- ✅ Create Placement Drives
- ✅ Manage Job Postings
- ✅ View Department Students
- ✅ Application Management
- ✅ Company-wise Placement Stats
- ✅ Salary Distribution Analytics
- ✅ Notification Broadcasting
- ✅ Student Search & Filters
- ✅ Export Reports (PDF/Excel)

### Admin Features
- ✅ System-wide Dashboard
- ✅ Student CRUD Operations
- ✅ Bulk Student Upload (CSV)
- ✅ TPO Management
- ✅ Company Onboarding
- ✅ Recruiter Management
- ✅ Global Analytics
- ✅ Placement Statistics
- ✅ Job Drive Management
- ✅ System Announcements

### Recruiter Features
- ✅ Candidate Viewing & Filtering
- ✅ Application Status Updates
- ✅ Bulk Resume Downloads
- ✅ Student Profile Access
- ✅ Job Drive Insights
- ✅ Shortlisting Tools
- ✅ Recruiter Dashboard

---

## 🔄 Complete System Workflows

### Workflow 1: Student Job Application
```
1. Student logs in → Dashboard
2. Browses available jobs (filtered by eligibility)
3. Views job details (company, requirements, salary)
4. Clicks "Apply" → Selects resume
5. Application submitted → Status: "Pending"
6. Notification sent to student
7. Recruiter reviews → Updates status
8. Student receives status update notification
```

### Workflow 2: Resume Upload & AI Processing
```
1. Student uploads PDF resume
2. File sent to ML service
3. PyMuPDF extracts text from PDF
4. Text sent to Groq LLM for parsing
5. LLM returns structured JSON:
   - Personal info (name, email, phone)
   - Education details
   - Work experience
   - Skills array
   - Projects
6. Data stored in MongoDB resumes collection
7. Student profile updated with skills
8. ATS score calculated
9. Improvement suggestions generated
10. Resume ready for applications
```

### Workflow 3: TPO Creates Placement Drive
```
1. TPO logs in → Dashboard
2. Navigates to "Create Drive"
3. Fills drive details:
   - Company selection
   - Position/Role
   - Eligibility criteria (CGPA, skills, dept)
   - Salary range
   - Application deadline
   - Location
4. Submits drive → Job created in DB
5. Notifications sent to eligible students
6. Students can now view and apply
7. TPO monitors applications
8. TPO can update drive status
```

### Workflow 4: Admin Onboards Company
```
1. Admin logs in → Companies section
2. Clicks "Add Company"
3. Enters company details:
   - Company name
   - Industry
   - Website
   - Description
4. Adds recruiters:
   - Recruiter name
   - Email
   - Auto-generated password
5. Company & recruiters created in DB
6. Recruiter receives credentials
7. Company available for job drives
```

---

## 📊 Analytics & Reporting

### Available Analytics

**TPO Dashboard:**
- Total students in department
- Placed vs Unplaced count
- Active job drives
- Application statistics
- Company-wise placements
- Salary distribution charts
- Placement trends over time
- Top recruiting companies

**Admin Dashboard:**
- System-wide student count
- Total placement percentage
- Department-wise statistics
- Company analytics
- TPO performance metrics
- Application volume trends
- Salary analytics across departments

**Recruiter Dashboard:**
- Total candidates viewed
- Applications received
- Shortlisted count
- Pending applications
- Job drive status
- Application funnel

### Report Generation
- **PDF Export**: Placement reports with charts
- **Excel Export**: Student data, application lists
- **CSV Upload**: Bulk student onboarding
- **Resume Bundle**: Zip file of all candidate resumes

---

## 🔐 Security Features

### Authentication Security
- ✅ **bcrypt Password Hashing**: Industry-standard password encryption
- ✅ **JWT Tokens**: Stateless authentication with expiration
- ✅ **HTTPS in Production**: All API calls encrypted
- ✅ **Token Validation**: Every request validates JWT signature
- ✅ **Role Extraction**: User role embedded in token

### Authorization Security
- ✅ **RBAC Middleware**: Route-level permission checks
- ✅ **Role Verification**: User role must match allowed roles
- ✅ **Resource Ownership**: Users can only access their data
- ✅ **Admin Isolation**: Admin routes completely separated

### Database Security
- ✅ **MongoDB Atlas**: Enterprise-grade security
- ✅ **IP Whitelisting**: Restricted database access
- ✅ **Encrypted Connections**: TLS/SSL for all DB connections
- ✅ **User Authentication**: Database-level user credentials
- ✅ **Connection Pooling**: Prevents connection exhaustion attacks

### API Security
- ✅ **CORS Configuration**: Controlled cross-origin access
- ✅ **Input Validation**: All inputs validated before processing
- ✅ **Error Sanitization**: No sensitive data in error messages
- ✅ **Rate Limiting**: (Can be added) Prevent API abuse

---

## 🏗️ System Architecture Highlights

### Microservices Design
```
Frontend Layer (Flutter + Next.js)
    ↓
API Gateway (Conceptual - via Render routing)
    ↓
Service Layer
    ├─ Go Backend (Business Logic)
    └─ ML Service (AI Processing)
    ↓
Data Layer (MongoDB Atlas)
```

### Service Communication
- **Frontend → Backend**: RESTful HTTP/HTTPS with JWT
- **Backend → ML**: HTTP POST with JSON payload
- **ML → Database**: Direct MongoDB connection
- **Backend → Database**: Official Go driver with connection pooling

### Data Flow Patterns

**Read Operations:**
```
Client → Backend Controller → Service Layer → MongoDB → Response
```

**Write Operations:**
```
Client → Backend Controller → Validation → Service Layer → MongoDB → Confirmation
```

**Resume Processing:**
```
Client → Backend → ML Service → Groq API → Parse → MongoDB → Update User
```

### Scalability Considerations
- **Stateless Services**: No server-side session storage
- **Horizontal Scaling**: Can add more service instances
- **Database Sharding**: MongoDB Atlas supports automatic sharding
- **Caching**: (Future) Can add Redis for frequent queries
- **CDN**: (Future) Can add CDN for static assets

### Performance Optimizations
- **Connection Pooling**: Reuse database connections (10-50 pool)
- **Indexed Queries**: MongoDB indexes on frequently queried fields
- **Lazy Loading**: Frontend loads data on-demand
- **Pagination**: Large datasets split into pages
- **Parallel Processing**: ML service handles concurrent requests

---

## 🚨 Troubleshooting

### Common Issues

**Flutter App Not Connecting to Backend:**
```dart
// Check API base URL in your service files
const String baseUrl = "https://campusnest-backend-lkue.onrender.com/api/v1";
```

**Backend Server Not Starting:**
```bash
# Check if MongoDB URI is valid
# Check if port 8080 is available
netstat -ano | findstr :8080  # Windows
lsof -i :8080                 # Mac/Linux

# Check environment variables
echo $MONGO_URI
echo $JWT_SECRET
```

**ML Service Resume Parsing Fails:**
```bash
# Verify Groq API key
# Check MongoDB connection
# Verify PDF is valid and accessible
# Check logs for detailed error
```

**JWT Token Expired:**
```
Error: "Invalid token" or "Token expired"
Solution: Login again to get fresh token
```

**MongoDB Connection Timeout:**
```
Solution: 
1. Check MongoDB Atlas IP whitelist
2. Verify MONGO_URI format
3. Check network connectivity
4. Verify database user credentials
```

---

## 📞 API Documentation Quick Reference

### Authentication
```http
POST /api/v1/auth/login
Content-Type: application/json

{
  "email": "user@example.com",
  "password": "password123"
}

Response 200:
{
  "token": "eyJhbGc...",
  "user": { ... },
  "role": "student"
}
```

### Get Jobs (Student)
```http
GET /api/v1/student/jobs
Authorization: Bearer <token>

Response 200:
{
  "jobs": [
    {
      "id": "...",
      "company_name": { "name": "Company Inc" },
      "position": "Software Engineer",
      "eligibility": { ... },
      "salary_range": "8-12 LPA",
      "status": "open"
    }
  ]
}
```

### Apply for Job
```http
POST /api/v1/student/jobs/:jobId/apply
Authorization: Bearer <token>
Content-Type: application/json

{
  "resume_id": "resume_object_id"
}

Response 200:
{
  "success": true,
  "application_id": "..."
}
```

### Parse Resume (ML)
```http
POST /resume
Content-Type: application/json

{
  "resume": "https://cloudinary.com/resume.pdf",
  "userId": "user_object_id",
  "resume_name": "John_Doe_Resume.pdf"
}

Response 200:
{
  "parsed_data": {
    "name": "John Doe",
    "email": "john@example.com",
    "skills": ["Python", "Java"],
    "education": [ ... ],
    "experience": [ ... ]
  },
  "resume_id": "..."
}
```

---

## 🎓 Educational Value & Learning Outcomes

This project demonstrates proficiency in:

### Backend Development
- ✅ RESTful API design and implementation
- ✅ Database schema design (NoSQL)
- ✅ Service-oriented architecture
- ✅ JWT authentication and authorization
- ✅ CORS and security best practices
- ✅ Error handling and logging
- ✅ Environment configuration management

### Frontend Development
- ✅ Cross-platform mobile development (Flutter/Dart)
- ✅ Modern web development (Next.js/React/TypeScript)
- ✅ State management and local storage
- ✅ API integration and HTTP clients
- ✅ Responsive UI design
- ✅ Role-based UI rendering

### Machine Learning & AI
- ✅ LLM integration (Groq API)
- ✅ PDF processing and text extraction
- ✅ Natural language processing
- ✅ Structured data extraction
- ✅ AI-powered resume analysis

### DevOps & Deployment
- ✅ Cloud deployment (Render)
- ✅ Database-as-a-Service (MongoDB Atlas)
- ✅ Environment variable management
- ✅ CI/CD with Git integration
- ✅ Health check monitoring

### Software Engineering Practices
- ✅ Clean code architecture
- ✅ Separation of concerns
- ✅ DRY principles
- ✅ Version control (Git)
- ✅ Documentation
- ✅ Modular design patterns

---

## 🤝 Contributing

Contributions are welcome! Please follow these guidelines:

1. **Fork the repository**
2. **Create a feature branch**: `git checkout -b feature/AmazingFeature`
3. **Commit changes**: `git commit -m 'Add AmazingFeature'`
4. **Push to branch**: `git push origin feature/AmazingFeature`
5. **Open Pull Request**

### Code Standards
- Go: Follow Go conventions, run `gofmt`
- Dart: Follow Dart style guide, run `dart format`
- TypeScript: Use ESLint configuration
- Python: Follow PEP 8 guidelines

---

## 📜 License

This project is part of an academic submission for DBMS coursework.

---

## 👨‍💻 Project Team

**Developer**: Justin D'Souza  
**GitHub**: [@D-Justin-Dsouza](https://github.com/D-Justin-Dsouza)  
**Repository**: [DBMS_Project](https://github.com/D-Justin-Dsouza/DBMS_Project)

---

## 🙏 Acknowledgments

- **Go Gin Framework**: High-performance web framework
- **Flutter Team**: Cross-platform mobile development
- **Next.js Team**: React framework for production
- **MongoDB Atlas**: Cloud database platform
- **Groq**: Fast LLM inference API
- **Render**: Cloud deployment platform

---

## 📈 Future Enhancements

### Planned Features
- [ ] Real-time chat between students and recruiters
- [ ] Video interview scheduling
- [ ] Advanced analytics with ML predictions
- [ ] Email notifications (SMTP integration)
- [ ] Document verification system
- [ ] Mobile push notifications
- [ ] Multi-language support
- [ ] Dark mode theme
- [ ] Advanced search with filters
- [ ] Export data to multiple formats
- [ ] Integration with LinkedIn
- [ ] Automated interview scheduling
- [ ] Skill assessment tests
- [ ] Company review and ratings

### Technical Improvements
- [ ] Redis caching layer
- [ ] GraphQL API option
- [ ] WebSocket for real-time updates
- [ ] Elasticsearch for advanced search
- [ ] Docker containerization
- [ ] Kubernetes orchestration
- [ ] Rate limiting middleware
- [ ] API versioning
- [ ] Comprehensive unit tests
- [ ] Integration tests
- [ ] Load testing
- [ ] Monitoring and alerting (Prometheus/Grafana)

---

## 📞 Support

For issues, questions, or suggestions:
- **GitHub Issues**: [Create an issue](https://github.com/D-Justin-Dsouza/DBMS_Project/issues)
- **Email**: Contact via GitHub profile

---

## 📸 Screenshots

*(Screenshots can be added here showing:)*
- Login screen
- Student dashboard
- Job listings
- Application tracking
- TPO analytics
- Admin panel
- Recruiter interface

---

**Built with ❤️ using Go, Flutter, Next.js, and Python**

---

## 📱 Features by Role

### 🎓 Student Features
- View available job drives
- Apply for jobs with resume
- Track application status
- Receive notifications
- Update skills and profile
- View placement statistics

### 👨‍💼 TPO Features
- Create and manage job drives
- View department-wise placement stats
- Send notifications to students
- Search and filter students
- Generate placement reports
- Manage drive applications

### 🏢 Recruiter Features
- View eligible candidates
- Download resumes in bulk
- Update application status
- Manage company job drives
- View candidate details
- Shortlist/reject candidates

### ⚙️ Admin Features
- Manage all students (add single/bulk via CSV)
- Manage companies and recruiters
- Create job drives
- View college-wide analytics
- Export comprehensive reports
- Send announcements to all

---

## 🗂️ Project Structure

```
DBMS_Project/
├── backend/                # Go/Gin REST API
│   ├── controllers/       # HTTP handlers
│   ├── models/           # Data models
│   ├── services/         # Business logic
│   ├── routes/           # API routes
│   ├── middleware/       # Auth middleware
│   └── config/           # Database config
│
├── frontend/             # Flutter mobile app
│   ├── lib/
│   │   ├── screens/      # UI screens
│   │   ├── student_screens/
│   │   ├── tpo_screens/
│   │   └── admin/
│   └── assets/           # Images & resources
│
├── web/                  # Next.js 15.2 web app
│   ├── app/              # Next.js app directory
│   ├── components/       # React 19 components
│   └── public/           # Static assets
│
├── ML/                   # Python ML service
│   ├── main.py          # Flask API
│   ├── models/          # ML models
│   └── requirements.txt
│
└── README.md            # This file
```

---

## 🔌 API Endpoints (Backend)

### Authentication
```
POST /auth/login - Login with email/password
```

### Student Routes
```
GET  /student/jobs - View available jobs
POST /student/jobs/:jobId/apply - Apply for job
GET  /student/applications - My applications
GET  /student/notifications - View notifications
```

### TPO Routes
```
POST /tpo/drives - Create job drive
GET  /tpo/drives - List all drives
GET  /tpo/analytics - Placement analytics
POST /tpo/notifications - Send notifications
GET  /tpo/students - Department students
```

### Admin Routes
```
POST /admin/student - Add single student
POST /admin/students/upload-csv - Bulk upload via CSV
GET  /admin/students - List all students
POST /admin/drives - Create job drive
GET  /admin/drives - List all drives
GET  /admin/analytics/placements - Placement stats
GET  /admin/analytics/companies - Company analytics
GET  /admin/companies - List all companies
POST /admin/company - Add company with recruiters
```

### Recruiter Routes
```
GET  /rec/candidates - View eligible candidates
GET  /rec/job-drives - Company job drives
PUT  /rec/job-drives/:jobId/students/status - Update application status
GET  /rec/resumes/download-all - Download all resumes
```

---

## 🛠️ Development (Local Backend Setup)

If you want to run the backend locally:

### Prerequisites
- Go 1.23+
- MongoDB (local or Atlas)

### Steps
```bash
cd backend

# Set environment variables
export MONGODB_URI="mongodb://localhost:27017/campusNestDB"
export JWT_SECRET="your-secret-key-here"

# Install dependencies
go mod download

# Run server
go run main.go
```

Server runs on: `http://localhost:8080`

---

## 📊 Database Collections

- **users** - Students, TPOs, Admins, Recruiters
- **jobs** - Job postings/drives
- **applications** - Student applications
- **companies** - Registered companies
- **resumes** - Uploaded resume files

---

## 🎨 Tech Stack

### Backend
- **Go 1.23** + Gin v1.10.1
- **MongoDB Driver v1.17**
- **JWT v5** (golang-jwt/jwt)
- **Bcrypt** (golang.org/x/crypto)
- **CORS** (gin-contrib/cors v1.7.6)

### Mobile Frontend (Flutter)
- **Flutter SDK 3.8.1** / Dart 3.8.1
- **http v0.13.5** (API calls)
- **shared_preferences v2.2.2** (Local storage)
- **google_fonts v4.0.4**
- **file_picker v8.0.6** (Resume upload)
- **fl_chart v0.68.0** (Charts)

### Web Frontend
- **Next.js 15.2.3** (React 19)
- **TypeScript 5**
- **Tailwind CSS 4**
- **Recharts v3.3.0** (Data visualization)
- **Lucide React v0.548** (Icons)
- **jsPDF v3.0.3** (PDF generation)

### ML Service
- **Python 3.13** + Flask 3.1.2
- **PyMuPDF v1.26.5** (PDF parsing)
- **Groq v0.32.0** (LLM API)
- **PyMongo v4.15.3**
- **Gunicorn v23.0.0** (WSGI server)

---

## 📝 Adding Students via CSV

### Sample CSV Format
```csv
firstName,lastName,email,rollNumber,department,gender,cgpa,skills,placedStatus
John,Doe,john.doe@college.edu,CS2021001,Computer Science,Male,8.5,Python;Java;React,Not Placed
Jane,Smith,jane.smith@college.edu,IT2021045,Information Technology,Female,9.2,JavaScript;SQL,Placed
```

### Upload Steps
1. Login as Admin
2. Navigate to Students → Upload CSV
3. Upload CSV to Cloudinary/file hosting
4. Use API: `POST /api/v1/admin/students/upload-csv`
   ```json
   {
     "csvUrl": "https://your-file-url.com/students.csv"
   }
   ```

**Default Password:** All uploaded students get password `password123`

---

## 🔐 Security Features

- JWT-based authentication
- Role-based access control (Student/TPO/Admin/Recruiter)
- Password hashing with Bcrypt
- Protected API routes with middleware
- Token expiration (72 hours)


