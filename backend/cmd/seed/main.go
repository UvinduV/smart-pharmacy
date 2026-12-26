// Command seed creates the database indexes and loads a small set of sample data.
//
//	go run ./cmd/seed          # safe to run again: existing records are kept
//	go run ./cmd/seed -reset   # drops the whole database first, then seeds
package main

import (
	"context"
	"flag"
	"log"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"golang.org/x/crypto/bcrypt"

	"pharmacy/internal/config"
	"pharmacy/internal/database"
	"pharmacy/internal/models"
)

func main() {
	reset := flag.Bool("reset", false, "drop the database before seeding")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	client, err := database.Connect(ctx, cfg.MongoURI)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer client.Disconnect(context.Background())
	db := client.Database(cfg.MongoDB)

	if *reset {
		log.Printf("dropping database %q", cfg.MongoDB)
		if err := db.Drop(ctx); err != nil {
			log.Fatalf("drop: %v", err)
		}
	}

	must(createIndexes(ctx, db), "indexes")
	must(seedUsers(ctx, db), "users")
	suppliers, err := seedSuppliers(ctx, db)
	must(err, "suppliers")
	drugs, err := seedDrugs(ctx, db, suppliers[0])
	must(err, "drugs")
	must(seedBatches(ctx, db, drugs, suppliers), "batches")
	must(seedCounter(ctx, db), "counters")

	log.Println("seed finished")
	log.Println("logins: admin@pharmacy.test / Admin@123, pharmacist@pharmacy.test / Pharma@123, cashier@pharmacy.test / Cashier@123")
}

func must(err error, what string) {
	if err != nil {
		log.Fatalf("seed %s: %v", what, err)
	}
	log.Printf("ok: %s", what)
}

// ---------- indexes ----------

func createIndexes(ctx context.Context, db *mongo.Database) error {
	type spec struct {
		col   string
		index mongo.IndexModel
	}
	specs := []spec{
		{models.ColUsers, mongo.IndexModel{Keys: bson.D{{Key: "email", Value: 1}}, Options: options.Index().SetUnique(true)}},
		{models.ColBatches, mongo.IndexModel{Keys: bson.D{{Key: "drug_id", Value: 1}, {Key: "expiry_date", Value: 1}}}},
		{models.ColBatches, mongo.IndexModel{Keys: bson.D{{Key: "drug_id", Value: 1}, {Key: "batch_no", Value: 1}}, Options: options.Index().SetUnique(true)}},
		{models.ColDrugs, mongo.IndexModel{Keys: bson.D{{Key: "name", Value: "text"}, {Key: "generic_name", Value: "text"}}}},
		{models.ColSales, mongo.IndexModel{Keys: bson.D{{Key: "created_at", Value: -1}}}},
		{models.ColSales, mongo.IndexModel{Keys: bson.D{{Key: "invoice_no", Value: 1}}, Options: options.Index().SetUnique(true)}},
		{models.ColPatients, mongo.IndexModel{Keys: bson.D{{Key: "phone", Value: 1}}, Options: options.Index().SetUnique(true)}},
		{models.ColInteractions, mongo.IndexModel{Keys: bson.D{{Key: "drug_a", Value: 1}, {Key: "drug_b", Value: 1}}, Options: options.Index().SetUnique(true)}},
	}
	for _, s := range specs {
		if _, err := db.Collection(s.col).Indexes().CreateOne(ctx, s.index); err != nil {
			return err
		}
	}
	return nil
}

// ---------- users ----------

func seedUsers(ctx context.Context, db *mongo.Database) error {
	users := []struct {
		name, email, password string
		role                  models.Role
	}{
		{"System Admin", "admin@pharmacy.test", "Admin@123", models.RoleAdmin},
		{"Main Pharmacist", "pharmacist@pharmacy.test", "Pharma@123", models.RolePharmacist},
		{"Front Cashier", "cashier@pharmacy.test", "Cashier@123", models.RoleCashier},
	}
	for _, u := range users {
		hash, err := bcrypt.GenerateFromPassword([]byte(u.password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		doc := models.User{
			Name: u.name, Email: u.email, PasswordHash: string(hash),
			Role: u.role, Active: true, CreatedAt: time.Now().UTC(),
		}
		if err := upsert(ctx, db, models.ColUsers, bson.M{"email": u.email}, doc); err != nil {
			return err
		}
	}
	return nil
}

// ---------- suppliers ----------

func seedSuppliers(ctx context.Context, db *mongo.Database) ([]bson.ObjectID, error) {
	list := []models.Supplier{
		{Name: "MediSupply Lanka", Phone: "0112345678", Email: "orders@medisupply.test", Address: "12 Galle Road, Colombo"},
		{Name: "HealthPlus Distributors", Phone: "0112456789", Email: "sales@healthplus.test", Address: "45 Kandy Road, Kadawatha"},
		{Name: "CarePharma Wholesale", Phone: "0112567890", Email: "info@carepharma.test", Address: "8 Main Street, Negombo"},
	}
	ids := make([]bson.ObjectID, 0, len(list))
	for _, s := range list {
		if err := upsert(ctx, db, models.ColSuppliers, bson.M{"name": s.Name}, s); err != nil {
			return nil, err
		}
		id, err := findID(ctx, db, models.ColSuppliers, bson.M{"name": s.Name})
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// ---------- drugs ----------

type drugSeed struct {
	name, category, unit string
	reorder              int
	cost, sell           int64 // cents per unit
}

var drugList = []drugSeed{
	{"Paracetamol 500mg", "Analgesic", "tablet", 200, 200, 350},
	{"Ibuprofen 400mg", "Analgesic", "tablet", 150, 400, 650},
	{"Aspirin 75mg", "Antiplatelet", "tablet", 100, 250, 400},
	{"Diclofenac 50mg", "Analgesic", "tablet", 100, 500, 800},
	{"Amoxicillin 500mg", "Antibiotic", "capsule", 120, 1200, 1800},
	{"Warfarin 5mg", "Anticoagulant", "tablet", 60, 900, 1400},
	{"Metformin 500mg", "Antidiabetic", "tablet", 150, 600, 950},
	{"Atorvastatin 20mg", "Statin", "tablet", 100, 1500, 2300},
	{"Amlodipine 5mg", "Antihypertensive", "tablet", 100, 700, 1100},
	{"Omeprazole 20mg", "Antacid", "capsule", 100, 800, 1250},
	{"Cetirizine 10mg", "Antihistamine", "tablet", 120, 300, 500},
	{"Salbutamol Inhaler", "Respiratory", "inhaler", 20, 45000, 62000},
}

// mainQuantity overrides the default 500 units of a drug's main batch, so some drugs are really low on stock.
// Warfarin: 30 + the 15 in its WAR-LOW batch = 45, below its reorder level of 60.
var mainQuantity = map[string]int{"Warfarin 5mg": 30}

// genericName turns "Paracetamol 500mg" into "paracetamol".
func genericName(name string) string {
	return strings.ToLower(strings.Fields(name)[0])
}

func seedDrugs(ctx context.Context, db *mongo.Database, defaultSupplier bson.ObjectID) (map[string]bson.ObjectID, error) {
	ids := map[string]bson.ObjectID{}
	for _, d := range drugList {
		doc := models.Drug{
			Name: d.name, GenericName: genericName(d.name), Category: d.category, Unit: d.unit,
			ReorderLevel: d.reorder, DefaultSupplierID: &defaultSupplier,
			Active: true, CreatedAt: time.Now().UTC(),
		}
		if err := upsert(ctx, db, models.ColDrugs, bson.M{"name": d.name}, doc); err != nil {
			return nil, err
		}
		id, err := findID(ctx, db, models.ColDrugs, bson.M{"name": d.name})
		if err != nil {
			return nil, err
		}
		ids[d.name] = id
	}
	return ids, nil
}

// ---------- batches ----------

func seedBatches(ctx context.Context, db *mongo.Database, drugs map[string]bson.ObjectID, suppliers []bson.ObjectID) error {
	now := time.Now().UTC()
	day := func(n int) time.Time { return now.AddDate(0, 0, n) }

	// Each drug gets a healthy batch. A few get extra batches to test alerts and low stock.
	type extra struct {
		drug      string
		batchNo   string
		qty       int
		expiryIn  int // days from now (negative = already expired)
		remaining int // 0 means "same as qty"
	}
	extras := []extra{
		{"Paracetamol 500mg", "PCM-N20", 300, 20, 0}, // expires in 20 days
		{"Amoxicillin 500mg", "AMX-N50", 200, 50, 0}, // expires in 50 days
		{"Cetirizine 10mg", "CET-N80", 250, 80, 0},   // expires in 80 days
		{"Ibuprofen 400mg", "IBU-OLD", 100, -10, 40}, // already expired
		{"Warfarin 5mg", "WAR-LOW", 80, 300, 15},     // low stock (below reorder level)
	}

	for i, d := range drugList {
		supplier := suppliers[i%len(suppliers)]
		code := strings.ToUpper(genericName(d.name))[:3]
		main := models.Batch{
			DrugID: drugs[d.name], BatchNo: code + "-A01",
			InitialQuantity: 500, Quantity: 500,
			CostPrice: d.cost, SellPrice: d.sell,
			ExpiryDate: day(540), SupplierID: supplier, ReceivedAt: day(-30),
		}
		if d.unit == "inhaler" {
			main.InitialQuantity, main.Quantity = 40, 40
		}
		if q, ok := mainQuantity[d.name]; ok {
			main.InitialQuantity, main.Quantity = q, q
		}
		if err := upsert(ctx, db, models.ColBatches, bson.M{"drug_id": main.DrugID, "batch_no": main.BatchNo}, main); err != nil {
			return err
		}
	}

	for _, e := range extras {
		var d drugSeed
		for _, x := range drugList {
			if x.name == e.drug {
				d = x
			}
		}
		remaining := e.remaining
		if remaining == 0 {
			remaining = e.qty
		}
		b := models.Batch{
			DrugID: drugs[e.drug], BatchNo: e.batchNo,
			InitialQuantity: e.qty, Quantity: remaining,
			CostPrice: d.cost, SellPrice: d.sell,
			ExpiryDate: day(e.expiryIn), SupplierID: suppliers[0], ReceivedAt: day(-60),
		}
		if err := upsert(ctx, db, models.ColBatches, bson.M{"drug_id": b.DrugID, "batch_no": b.BatchNo}, b); err != nil {
			return err
		}
	}
	return nil
}

// ---------- counters ----------

func seedCounter(ctx context.Context, db *mongo.Database) error {
	return upsert(ctx, db, models.ColCounters, bson.M{"_id": "invoice"}, models.Counter{ID: "invoice", Seq: 0})
}

// ---------- helpers ----------

// upsert inserts doc only if nothing matches filter, so running the seed again is safe.
func upsert(ctx context.Context, db *mongo.Database, col string, filter bson.M, doc any) error {
	_, err := db.Collection(col).UpdateOne(ctx, filter, bson.M{"$setOnInsert": doc}, options.UpdateOne().SetUpsert(true))
	return err
}

func findID(ctx context.Context, db *mongo.Database, col string, filter bson.M) (bson.ObjectID, error) {
	var out struct {
		ID bson.ObjectID `bson:"_id"`
	}
	err := db.Collection(col).FindOne(ctx, filter).Decode(&out)
	return out.ID, err
}
