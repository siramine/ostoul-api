package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/bootstrap"
	devicespg "github.com/ostoul/ostoul-api/internal/devices/postgres"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/traccar"
	"github.com/ostoul/ostoul-api/pkg/geo"
)

type seedVeh struct {
	id, plate, model, status, deviceID, serial, imei, driverID, fleetID string
	lat, lng, speed                                                     float64
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	logger := logx.New(cfg.LogLevel)
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		logger.Error("begin", "err", err)
		os.Exit(1)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := clearSeedData(ctx, tx); err != nil {
		logger.Error("cleanup", "err", err)
		os.Exit(1)
	}
	if err := insertSeedData(ctx, tx); err != nil {
		logger.Error("seed", "err", err)
		os.Exit(1)
	}
	if err := tx.Commit(ctx); err != nil {
		logger.Error("commit", "err", err)
		os.Exit(1)
	}

	if synced, err := syncTraccarDevices(ctx, pool, cfg); err != nil {
		logger.Error("traccar sync", "err", err)
		// Seed rows are already committed; warn but don't fail the seed.
		fmt.Printf("warning: traccar device sync failed: %v\n", err)
	} else if synced > 0 {
		fmt.Printf("  traccar: synced %d device mappings via DeviceService.EnsureMapping\n", synced)
	}

	n := seedCount()
	fmt.Println("seed complete (local/dev only — never run in production):")
	fmt.Println("  tenant: org_atlas")
	fmt.Printf("  vehicles/devices/drivers: %d\n", n)
	fmt.Println("  fleet/vehicles/devices/positions/trips/alerts/geofences linked")
	fmt.Println("  branches + sites on real Morocco hubs (A1 / A7 corridors)")
	fmt.Println("  catalog domains seeded with matching plates, drivers, sites, models")
	fmt.Println("  hardware catalogue: curated Traccar devices (FMC130/FMB920 fleet + gt06/osmand/…)")
	fmt.Println("  field ops: inventory (stock↔device linked), warranty/RMA, tickets, maintenance, dispatch ops, hardware catalogue")
	fmt.Println("  rental: customers → plans → agreements (draft/reserved/active/overdue/returned/stolen)")
	fmt.Println("  rental: checkout/return/damage, limits/breaches, charges, stolen↔immobilize linked")
	fmt.Println("  school: students↔guardians↔routes/stops↔assignments↔runs/attendance↔calendar↔safety↔push")
	fmt.Println("  cold-chain: channels/thresholds, live VCS probes, excursions, calibrations, shipment↔job")
	fmt.Println("  daily ops: jobs, stops, messages, shifts, fuel, hitch, DVIR, gates")
	fmt.Println("  login: dispatcher@atlas-transport.ma / password")
	fmt.Println("  login: admin@atlas-transport.ma / password")
	fmt.Println("  login: viewer@atlas-transport.ma / password")
	fmt.Println("  login: driver@atlas-transport.ma / password  (My Jobs)")
	fmt.Println("  login: ops@atlas-transport.ma / password  (custom Fleet Ops role)")
	fmt.Println("  production first Admin: go run ./cmd/bootstrap (see docs/deploy.md)")
}

// clearSeedData removes prior demo rows (seed_* and traccar: positions) in
// child→parent order so re-seeding is idempotent.
func clearSeedData(ctx context.Context, tx pgx.Tx) error {
	queries := []string{
		`DELETE FROM job_pods WHERE id LIKE 'seed_%' OR job_id LIKE 'seed_%' OR job_id LIKE 'job_demo_%'`,
		`DELETE FROM job_events WHERE id LIKE 'seed_%' OR job_id LIKE 'seed_%' OR job_id LIKE 'job_demo_%'`,
		`DELETE FROM job_stops WHERE id LIKE 'seed_%' OR job_id LIKE 'seed_%' OR job_id LIKE 'job_demo_%'`,
		`DELETE FROM jobs WHERE id LIKE 'seed_%' OR id LIKE 'job_demo_%'`,
		`DELETE FROM job_recurring_schedules WHERE id LIKE 'seed_%'`,
		`DELETE FROM job_templates WHERE id LIKE 'seed_%'`,
		`DELETE FROM job_failure_reasons WHERE id LIKE 'seed_%'`,
		`DELETE FROM fuel_logs WHERE id LIKE 'seed_%'`,
		`DELETE FROM driver_shifts WHERE id LIKE 'seed_%'`,
		`DELETE FROM dvir_defects WHERE submission_id LIKE 'seed_%'`,
		`DELETE FROM dvir_submissions WHERE id LIKE 'seed_%'`,
		`DELETE FROM driver_messages WHERE id LIKE 'seed_%'`,
		`DELETE FROM notifications WHERE id LIKE 'seed_%' OR source_id LIKE 'seed_%'`,
		`DELETE FROM support_ticket_notes WHERE id LIKE 'seed_%' OR ticket_id LIKE 'seed_%'`,
		`DELETE FROM support_tickets WHERE id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%' OR device_id LIKE 'seed_%'`,
		`DELETE FROM coldchain_export_rows WHERE export_id LIKE 'seed_%'`,
		`DELETE FROM coldchain_compliance_exports WHERE id LIKE 'seed_%'`,
		`DELETE FROM coldchain_calibrations WHERE id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%'`,
		`DELETE FROM coldchain_excursions WHERE id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%'`,
		`DELETE FROM coldchain_thresholds WHERE id LIKE 'seed_%' OR channel_id LIKE 'seed_%'`,
		`DELETE FROM coldchain_channels WHERE id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%'`,
		`DELETE FROM coldchain_shipment_profiles WHERE id LIKE 'seed_%' OR job_id LIKE 'seed_%'`,
		`DELETE FROM rental_stolen_cases WHERE id LIKE 'seed_%' OR agreement_id LIKE 'seed_%'`,
		`DELETE FROM rental_limit_breaches WHERE id LIKE 'seed_%' OR agreement_id LIKE 'seed_%'`,
		`DELETE FROM rental_agreement_geofences WHERE agreement_id LIKE 'seed_%'`,
		`DELETE FROM rental_vehicle_blocks WHERE id LIKE 'seed_%' OR agreement_id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%'`,
		`DELETE FROM rental_usage_charges WHERE id LIKE 'seed_%' OR agreement_id LIKE 'seed_%'`,
		`DELETE FROM rental_checkouts WHERE id LIKE 'seed_%' OR agreement_id LIKE 'seed_%'`,
		`DELETE FROM rental_returns WHERE id LIKE 'seed_%' OR agreement_id LIKE 'seed_%'`,
		`DELETE FROM rental_damage_reports WHERE id LIKE 'seed_%' OR agreement_id LIKE 'seed_%'`,
		`DELETE FROM rental_agreements WHERE id LIKE 'seed_%' OR customer_id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%'`,
		`DELETE FROM rental_rate_plans WHERE id LIKE 'seed_%'`,
		`DELETE FROM rental_customers WHERE id LIKE 'seed_%'`,
		`DELETE FROM mobile_push_tokens WHERE tenant_id = 'org_atlas' AND (subject_id LIKE 'seed_%' OR id LIKE 'seed_%')`,
		`DELETE FROM school_guardian_auth_challenges WHERE tenant_id = 'org_atlas' OR guardian_id LIKE 'seed_%'`,
		`DELETE FROM school_share_links WHERE id LIKE 'seed_%' OR tenant_id = 'org_atlas'`,
		`DELETE FROM school_calendar_exceptions WHERE id LIKE 'seed_%' OR tenant_id = 'org_atlas'`,
		`DELETE FROM school_attendance WHERE id LIKE 'seed_%' OR run_id LIKE 'seed_%' OR student_id LIKE 'seed_%'`,
		`DELETE FROM school_run_stops WHERE run_id LIKE 'seed_%' OR stop_id LIKE 'seed_%'`,
		`DELETE FROM school_runs WHERE id LIKE 'seed_%' OR assignment_id LIKE 'seed_%' OR route_id LIKE 'seed_%'`,
		`DELETE FROM school_stop_passengers WHERE stop_id LIKE 'seed_%' OR student_id LIKE 'seed_%'`,
		`DELETE FROM school_stops WHERE id LIKE 'seed_%' OR route_id LIKE 'seed_%'`,
		`DELETE FROM school_route_assignments WHERE id LIKE 'seed_%' OR route_id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%'`,
		`DELETE FROM school_guardian_links WHERE id LIKE 'seed_%' OR student_id LIKE 'seed_%' OR guardian_id LIKE 'seed_%'`,
		`DELETE FROM school_students WHERE id LIKE 'seed_%'`,
		`DELETE FROM school_guardians WHERE id LIKE 'seed_%'`,
		`DELETE FROM school_routes WHERE id LIKE 'seed_%'`,
		`DELETE FROM school_tenant_settings WHERE tenant_id = 'org_atlas'`,
		`DELETE FROM immobilize_requests WHERE id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%' OR agreement_id LIKE 'seed_%'`,
		`DELETE FROM immobilize_tenant_policy WHERE tenant_id = 'org_atlas'`,
		`DELETE FROM rma_cases WHERE id LIKE 'seed_%' OR device_id LIKE 'seed_%' OR warranty_id LIKE 'seed_%'`,
		`DELETE FROM device_warranties WHERE id LIKE 'seed_%' OR device_id LIKE 'seed_%'`,
		`UPDATE hardware_stock_items SET sim_id=NULL WHERE id LIKE 'seed_%' OR site_id LIKE 'seed_%' OR device_id LIKE 'seed_%'`,
		`UPDATE hardware_stock_sims SET item_id=NULL WHERE id LIKE 'seed_%' OR site_id LIKE 'seed_%' OR device_id LIKE 'seed_%'`,
		`DELETE FROM hardware_stock_sims WHERE id LIKE 'seed_%' OR site_id LIKE 'seed_%' OR device_id LIKE 'seed_%' OR item_id LIKE 'seed_%'`,
		`DELETE FROM hardware_stock_items WHERE id LIKE 'seed_%' OR site_id LIKE 'seed_%' OR device_id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%'`,
		`DELETE FROM work_order_attachments WHERE id LIKE 'seed_%' OR work_order_id LIKE 'seed_%'`,
		`DELETE FROM work_order_lines WHERE id LIKE 'seed_%' OR work_order_id LIKE 'seed_%'`,
		`DELETE FROM positions WHERE id LIKE 'seed_%' OR id LIKE 'traccar:%'`,
		`DELETE FROM webhook_deliveries WHERE id LIKE 'seed_%' OR webhook_id LIKE 'seed_%'`,
		`DELETE FROM alerts WHERE id LIKE 'seed_%'`,
		`DELETE FROM trips WHERE id LIKE 'seed_%'`,
		`DELETE FROM geofence_events WHERE id LIKE 'seed_%'`,
		`DELETE FROM vehicle_geofence_state WHERE geofence_id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%'`,
		`DELETE FROM geofences WHERE id LIKE 'seed_%'`,
		`DELETE FROM device_assignments WHERE device_id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%' OR id LIKE 'asg_backfill_seed_%' OR id LIKE 'asg_seed_%'`,
		`DELETE FROM vehicle_current_state WHERE vehicle_id LIKE 'seed_%'`,
		`DELETE FROM device_mappings WHERE ostoul_device_id LIKE 'seed_%'`,
		`DELETE FROM installation_sessions WHERE id LIKE 'seed_%' OR device_id LIKE 'seed_%' OR vehicle_id LIKE 'seed_%'`,
		`DELETE FROM devices WHERE id LIKE 'seed_%'`,
		`DELETE FROM vehicles WHERE id LIKE 'seed_%'`,
		`DELETE FROM fleets WHERE id LIKE 'seed_%'`,
		`DELETE FROM co_driver_pairs WHERE id LIKE 'seed_%'`,
		`DELETE FROM work_orders WHERE id LIKE 'seed_%'`,
		`DELETE FROM maintenance_templates WHERE id LIKE 'seed_%'`,
		`DELETE FROM maintenance_vendors WHERE id LIKE 'seed_%'`,
		`DELETE FROM compliance_docs WHERE id LIKE 'seed_%'`,
		`DELETE FROM compliance_doc_types WHERE id LIKE 'seed_%'`,
		`DELETE FROM maintenance_reminder_settings WHERE tenant_id = 'org_atlas'`,
		`DELETE FROM driver_documents WHERE id LIKE 'seed_%' OR driver_id LIKE 'seed_%'`,
		`DELETE FROM driver_training WHERE id LIKE 'seed_%' OR driver_id LIKE 'seed_%'`,
		`DELETE FROM driver_incidents WHERE id LIKE 'seed_%' OR driver_id LIKE 'seed_%'`,
		`DELETE FROM driver_reminder_settings WHERE tenant_id = 'org_atlas'`,
		`DELETE FROM saved_list_views WHERE id LIKE 'seed_%' OR tenant_id = 'org_atlas'`,
		`DELETE FROM tenant_retention_settings WHERE tenant_id = 'org_atlas'`,
		`UPDATE tenants SET logo_storage_key='', report_header='', report_footer='' WHERE id = 'org_atlas'`,
		`DELETE FROM ifta_crossings WHERE id LIKE 'seed_%'`,
		`DELETE FROM assets WHERE id LIKE 'seed_%'`,
		`DELETE FROM drivers WHERE id LIKE 'seed_%'`,
		`DELETE FROM vehicle_classes WHERE id LIKE 'seed_%'`,
		`DELETE FROM vehicle_groups WHERE id LIKE 'seed_%'`,
		`DELETE FROM sites WHERE id LIKE 'seed_%'`,
		`DELETE FROM branch_members WHERE branch_id LIKE 'seed_%' OR tenant_id = 'org_atlas'`,
		`DELETE FROM branches WHERE id LIKE 'seed_%'`,
		`DELETE FROM custom_roles WHERE id LIKE 'seed_%'`,
		`DELETE FROM webhooks WHERE id LIKE 'seed_%'`,
		`DELETE FROM ota_campaigns WHERE id LIKE 'seed_%'`,
		`DELETE FROM firmware_releases WHERE id LIKE 'seed_%'`,
		`DELETE FROM device_models WHERE id LIKE 'seed_%'`,
		// Drop legacy first-party demo SKUs if any remain from older seeds.
		`DELETE FROM device_models WHERE name IN ('OST-T400','OST-T200')`,
		`DELETE FROM firmware_releases WHERE model IN ('OST-T400','OST-T200')`,
		`DELETE FROM ota_campaigns WHERE model IN ('OST-T400','OST-T200')`,
		`DELETE FROM org_users WHERE id LIKE 'seed_%' OR id IN ('user_dispatcher','user_viewer','user_admin','user_driver','user_ops')`,
		`DELETE FROM tenant_memberships WHERE user_id IN ('user_driver','user_ops')`,
		`DELETE FROM users WHERE id IN ('user_driver','user_ops')`,
		`UPDATE users SET driver_id='' WHERE driver_id LIKE 'seed_%'`,
		`DELETE FROM api_keys WHERE id LIKE 'seed_%'`,
		`DELETE FROM audit_entries WHERE id LIKE 'seed_%'`,
		`DELETE FROM feature_flags WHERE id LIKE 'seed_%'`,
		`DELETE FROM gdpr_requests WHERE id LIKE 'seed_%'`,
		`DELETE FROM sso_connections WHERE id LIKE 'seed_%'`,
		`DELETE FROM alert_rules WHERE id LIKE 'seed_%'`,
	}
	for _, q := range queries {
		if _, err := tx.Exec(ctx, q); err != nil {
			return fmt.Errorf("%s: %w", q, err)
		}
	}
	return nil
}

func insertSeedData(ctx context.Context, tx pgx.Tx) error {
	const tenant = "org_atlas"
	now := time.Now().UTC()

	// Migration 000040 purges seed logins from goose Ups; recreate them for local/dev only.
	if err := bootstrap.EnsureDevSeedLogins(ctx, tx); err != nil {
		return fmt.Errorf("dev seed logins: %w", err)
	}

	// Stable IDs used across tables.
	const (
		fleetID      = "seed_flt_casa"
		fleetNorthID = "seed_flt_north"

		brCasa  = "seed_br_casa"
		brNorth = "seed_br_north"

		roleFleetOps = "seed_role_fleet_ops"

		clsVan    = "seed_cls_1"
		clsReefer = "seed_cls_2"
		clsHeavy  = "seed_cls_3"

		grpCasa    = "seed_grp_1"
		grpCoastal = "seed_grp_2"
		grpNorth   = "seed_grp_3"

		siteCasa      = "seed_site_1"
		siteTangier   = "seed_site_2"
		siteRabat     = "seed_site_3"
		siteKenitra   = "seed_site_4"
		siteMarrakech = "seed_site_5"
		siteAgadir    = "seed_site_6"
		siteSidiM     = "seed_site_7"

		drvYoussef = "seed_drv_1"
		drvSalma   = "seed_drv_2"
		drvKarim   = "seed_drv_3"
		drvOmar    = "seed_drv_4"
		drvRachid  = "seed_drv_5"
		drvFZ      = "seed_drv_6"

		veh1 = "seed_veh_1"
		veh2 = "seed_veh_2"
		veh3 = "seed_veh_3"
		veh4 = "seed_veh_4"
		veh5 = "seed_veh_5"
		veh6 = "seed_veh_6"
		veh7 = "seed_veh_7"
		veh8 = "seed_veh_8"

		dev1 = "seed_dev_1"
		dev2 = "seed_dev_2"
		dev3 = "seed_dev_3"
		dev4 = "seed_dev_4"
		dev5 = "seed_dev_5"
		dev6 = "seed_dev_6"
		dev7 = "seed_dev_7"
		dev8 = "seed_dev_8"

		gfCasa = "seed_gf_1"
		gfPort = "seed_gf_2"
		gfYard = "seed_gf_3"

		vendorCasa  = "seed_mv_1"
		vendorNorth = "seed_mv_2"
		tplPrevent  = "seed_mt_1"
		tplBrake    = "seed_mt_2"

		modelPrimary    = "FMC130" // Teltonika 4G+CAN — majority Atlas fleet
		modelSecondary  = "FMB920" // Teltonika compact — light / coastal units
		fwPrimaryStable = "03.28.07.Rev.00"
		fwPrimaryStaged = "03.28.08.Rev.00"
		fwSecondary     = "03.27.10.Rev.00"
	)

	plate := map[string]string{
		veh1: "45219-A-6",
		veh2: "22841-B-1",
		veh3: "51120-C-16",
		veh4: "33450-D-6",
		veh5: "88710-A-7",
		veh6: "10234-B-6",
		veh7: "66102-C-1",
		veh8: "19002-A-16",
	}

	mustExec := func(sql string, args ...any) error {
		_, err := tx.Exec(ctx, sql, args...)
		if err != nil {
			snippet := sql
			if len(snippet) > 120 {
				snippet = snippet[:120] + "…"
			}
			return fmt.Errorf("%s: %w", strings.TrimSpace(snippet), err)
		}
		return nil
	}

	// --- org catalog (auth-linked dispatcher/viewer/admin come from EnsureDevSeedLogins) ---
	if err := mustExec(`
		INSERT INTO custom_roles (id, tenant_id, name, description, permissions, created_at, updated_at) VALUES
		($2,$1,'Fleet Ops','Branch fleet manager — vehicles, drivers, jobs, work orders',
		 ARRAY['vehicles.read','vehicles.write','drivers.read','drivers.write','jobs.read','jobs.write',
		       'work_orders.read','work_orders.write','catalog.write'],$3,$3)
	`, tenant, roleFleetOps, now); err != nil {
		return err
	}

	const passHash = "$2a$10$TLTrwUuv7FeKDHFE8mQby.CU1I12jarBrpNS2pTfrDAnHfonPZhHu" // password
	if err := mustExec(`
		INSERT INTO users (id, email, name, password_hash, status, email_verified_at) VALUES
		('user_ops','ops@atlas-transport.ma','Sara Idrissi',$1,'active',$2)
		ON CONFLICT (id) DO UPDATE SET
			email=EXCLUDED.email, name=EXCLUDED.name, password_hash=EXCLUDED.password_hash,
			status='active', email_verified_at=COALESCE(users.email_verified_at, EXCLUDED.email_verified_at)`,
		passHash, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO tenant_memberships (tenant_id, user_id, role) VALUES
		($1,'user_ops',$2)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		tenant, roleFleetOps); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active) VALUES
		('user_ops',$1,'user_ops','Sara Idrissi','ops@atlas-transport.ma','Fleet Ops','active',true,'1h ago'),
		('seed_ou_3',$1,NULL,'Fatima Finance','finance@atlas-transport.ma','Viewer','invited',false,'—')
	`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO branches (id, tenant_id, name, code, address, city, contact, notes, created_at, updated_at) VALUES
		($2,$1,'Casablanca Metro','CAS','Bd Zerktouni, Ain Sebaa','Casablanca','+212522000111',
		 'HQ + coastal / southern depots',$3,$3),
		($4,$1,'North Corridor','TNG','Port Tanger Med complex','Tangier','+212539000222',
		 'Tangier Med + Kenitra staging',$3,$3)
	`, tenant, brCasa, now, brNorth); err != nil {
		return err
	}

	casaX, casaY := latLngToMapXY(placeCasaDC[0], placeCasaDC[1])
	tngX, tngY := latLngToMapXY(placeTangierMed[0], placeTangierMed[1])
	rbaX, rbaY := latLngToMapXY(placeRabatAgdal[0], placeRabatAgdal[1])
	kenX, kenY := latLngToMapXY(placeKenitra[0], placeKenitra[1])
	marX, marY := latLngToMapXY(placeMarrakech[0], placeMarrakech[1])
	agaX, agaY := latLngToMapXY(placeAgadir[0], placeAgadir[1])
	sidX, sidY := latLngToMapXY(placeSidiMaarouf[0], placeSidiMaarouf[1])

	if err := mustExec(`
		INSERT INTO sites (id, tenant_id, name, type, address, city, contact, vehicles_present, hours, x, y, branch_id) VALUES
		($2,$1,'Casablanca DC','depot','Bd Zerktouni, Ain Sebaa','Casablanca','+212522000111',3,'24/7',$8,$9,$16),
		($3,$1,'Tangier Med','port','Port Tanger Med, Ksar Sghir','Tangier','+212539000222',1,'06:00–22:00',$10,$11,$17),
		($4,$1,'Rabat Hub','hub','Av. Hassan II, Agdal','Rabat','+212537000333',2,'07:00–19:00',$12,$13,$16),
		($5,$1,'Kenitra Staging','depot','Zone industrielle, Kenitra','Kenitra','+212537000444',0,'06:00–20:00',$14,$15,$17),
		($6,$1,'Marrakech Depot','depot','Route de Casablanca, Gueliz','Marrakech','+212524000555',1,'07:00–19:00',$18,$19,$16),
		($7,$1,'Agadir Yard','yard','Zone portuaire Anza','Agadir','+212528000666',1,'06:00–22:00',$20,$21,$16),
		($22,$1,'Sidi Maarouf Hub','hub','Sidi Maarouf, Californie','Casablanca','+212522000777',0,'07:00–21:00',$23,$24,$16)
	`, tenant, siteCasa, siteTangier, siteRabat, siteKenitra, siteMarrakech, siteAgadir,
		casaX, casaY, tngX, tngY, rbaX, rbaY, kenX, kenY,
		brCasa, brNorth, marX, marY, agaX, agaY,
		siteSidiM, sidX, sidY); err != nil {
		return err
	}

	// Class counts: van=3 (veh1,4,7), reefer=1 (veh2), heavy=4 (veh3,5,6,8)
	if err := mustExec(`
		INSERT INTO vehicle_classes (id, tenant_id, name, capacity, fuel_type, marker_color, vehicle_count) VALUES
		($2,$1,'Cargo Van','1.2 t','Diesel','#2f9e44',3),
		($3,$1,'Refrigerated','3.5 t','Diesel','#1971c2',1),
		($4,$1,'Heavy Truck','18 t','Diesel','#e03131',4)
	`, tenant, clsVan, clsReefer, clsHeavy); err != nil {
		return err
	}

	// Groups: Casa metro=4 (veh1,4,6,7), coastal child=2 (veh2,8), north=2 (veh3,5)
	if err := mustExec(`
		INSERT INTO vehicle_groups (id, tenant_id, name, parent, manager, vehicle_count, region) VALUES
		($2,$1,'Casablanca Metro','','Amine Kaabouch',4,'MA-CAS'),
		($3,$1,'Coastal Distribution',$2,'Salma Bennani',2,'MA-RBA'),
		($4,$1,'North Corridor','','Karim Tazi',2,'MA-TNG')
	`, tenant, grpCasa, grpCoastal, grpNorth); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO device_models (
			id, tenant_id, name, manufacturer, protocol, decoder, capabilities, firmware_compat,
			cap_can, cap_fuel_probe, cap_camera, cap_temp, cap_io, cap_backup_battery,
			certifications, protocol_notes, compatibility_rules
		) VALUES
		-- Curated Traccar-supported catalogue (source: https://www.traccar.org/devices).
		-- Protocol + port match Traccar defaults. Capability flags are conservative (hardware may need accessories).
		-- Fleet devices / OTA / stock use FMC130 (primary) and FMB920 (secondary).
		('seed_dm_osmand',$1,'Traccar Client','Traccar','osmand','http','gps','',
			FALSE, FALSE, FALSE, FALSE, FALSE, FALSE,
			'', 'OsmAnd HTTP protocol (port 5055). Used by ostoul-simulate and Traccar Client app.',
			'{"traccarProtocol":"osmand","traccarPort":5055,"source":"https://www.traccar.org/devices","device":"Traccar Client"}'::jsonb),
		('seed_dm_fmb920',$1,'FMB920','Teltonika','teltonika','codec8','ignition,gps,io','03.27.x',
			FALSE, FALSE, FALSE, FALSE, TRUE, TRUE,
			'CE, E-mark', 'Teltonika Codec (port 5027). Compact 2G tracker; I/O + backup battery typical.',
			'{"traccarProtocol":"teltonika","traccarPort":5027,"source":"https://www.traccar.org/devices","device":"FMB920"}'::jsonb),
		('seed_dm_fmb125',$1,'FMB125','Teltonika','teltonika','codec8','ignition,gps,io,1wire','03.27.x',
			FALSE, TRUE, FALSE, TRUE, TRUE, TRUE,
			'CE, E-mark', 'Teltonika Codec (port 5027). RS232/1-Wire — fuel + temp probe when accessory fitted.',
			'{"traccarProtocol":"teltonika","traccarPort":5027,"source":"https://www.traccar.org/devices","device":"FMB125","accessories":["1wire_fuel_probe","1wire_temp"]}'::jsonb),
		('seed_dm_fmb140',$1,'FMB140','Teltonika','teltonika','codec8','ignition,gps,can,io','03.27.x',
			TRUE, FALSE, FALSE, FALSE, TRUE, TRUE,
			'CE, E-mark', 'Teltonika Codec (port 5027). Built-in CAN reader for fleet trucks/vans.',
			'{"traccarProtocol":"teltonika","traccarPort":5027,"source":"https://www.traccar.org/devices","device":"FMB140"}'::jsonb),
		('seed_dm_fmc130',$1,'FMC130','Teltonika','teltonika','codec8','ignition,gps,can,io,4g,temp','03.28.x',
			TRUE, FALSE, FALSE, TRUE, TRUE, TRUE,
			'CE, E-mark', 'Teltonika Codec (port 5027). 4G LTE + CAN; primary Atlas fleet SKU (reefer temp when probe fitted).',
			'{"traccarProtocol":"teltonika","traccarPort":5027,"source":"https://www.traccar.org/devices","device":"FMC130","sim":"4G","notes":"Atlas primary — Casablanca metro","accessories":["1wire_temp"]}'::jsonb),
		('seed_dm_gt06n',$1,'GT06N','Concox','gt06','gt06','ignition,gps','',
			FALSE, FALSE, FALSE, FALSE, TRUE, TRUE,
			'CE', 'GT06 binary (port 5023). Widely cloned family — configure device to GT06, not clones port guessing.',
			'{"traccarProtocol":"gt06","traccarPort":5023,"source":"https://www.traccar.org/devices","device":"GT06N"}'::jsonb),
		('seed_dm_jmvl03',$1,'JM-VL03','Jimi','gt06','gt06','ignition,gps,4g','',
			FALSE, FALSE, FALSE, FALSE, TRUE, TRUE,
			'CE', 'GT06 (port 5023). 4G vehicle tracker common in MENA retail installs.',
			'{"traccarProtocol":"gt06","traccarPort":5023,"source":"https://www.traccar.org/devices","device":"JM-VL03","sim":"4G"}'::jsonb),
		('seed_dm_gps103',$1,'GPS-103','Coban','gps103','gps103','gps','',
			FALSE, FALSE, FALSE, FALSE, FALSE, TRUE,
			'', 'GPS103 text protocol (port 5001). Legacy Coban-style trackers.',
			'{"traccarProtocol":"gps103","traccarPort":5001,"source":"https://www.traccar.org/devices","device":"GPS-103"}'::jsonb),
		('seed_dm_st901',$1,'Sinotrack ST-901','Sinotrack','h02','h02','gps','',
			FALSE, FALSE, FALSE, FALSE, FALSE, TRUE,
			'CE', 'H02 text/binary mix (port 5013). Common low-cost wired tracker in Maghreb market.',
			'{"traccarProtocol":"h02","traccarPort":5013,"source":"https://www.traccar.org/devices","device":"Sinotrack ST-901"}'::jsonb),
		('seed_dm_gl300',$1,'GL300','Queclink','gl200','gl200','gps,battery','',
			FALSE, FALSE, FALSE, FALSE, FALSE, TRUE,
			'CE, PTCRB', 'Queclink GL200 family (port 5004). Portable/asset tracker — not a hardwired ignition unit.',
			'{"traccarProtocol":"gl200","traccarPort":5004,"source":"https://www.traccar.org/devices","device":"GL300","vehicleClasses":["asset","trailer"]}'::jsonb),
		('seed_dm_vl502',$1,'Jimi IoT VL502','Jimi','jt808','jt808','ignition,gps,4g','',
			FALSE, FALSE, FALSE, FALSE, TRUE, TRUE,
			'CE', 'JT808 / Huabao family (port 5015). 4G OBD-style / vehicle unit.',
			'{"traccarProtocol":"jt808","traccarPort":5015,"source":"https://www.traccar.org/devices","device":"Jimi IoT VL502","sim":"4G"}'::jsonb)
	`, tenant); err != nil {
		return err
	}
	// D5: Enterprise immobilize capability on primary fleet SKUs (Teltonika).
	if err := mustExec(`
		UPDATE device_models SET cap_immobilize=TRUE
		WHERE tenant_id=$1 AND name IN ('FMC130','FMB920','FMB140','FMB125')
	`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO firmware_releases (id, tenant_id, version, model, rollout, size, released, notes) VALUES
		('seed_fw_1',$1,$2,$3,'stable','4.2 MB','2026-06-01','FMC130 CAN debounce + LTE modem stability'),
		('seed_fw_2',$1,$4,$3,'staged','4.3 MB','2026-07-10','FMC130 staged — ignition sampling fix'),
		('seed_fw_3',$1,$5,$6,'stable','3.1 MB','2026-05-15','FMB920 baseline GPS stack')
	`, tenant, fwPrimaryStable, modelPrimary, fwPrimaryStaged, fwSecondary, modelSecondary); err != nil {
		return err
	}

	// --- drivers (one per vehicle; curated names + generated Moroccan names) ---
	vehicleCount := seedCount()
	driverCount := vehicleCount
	if driverCount < 8 {
		driverCount = 8
	}
	if err := mustExec(`
		INSERT INTO drivers (id, tenant_id, name, status, vehicle_plate, phone, license, safety, last_trip, branch_id,
			employee_id, employment_status, email, license_class, license_number, license_expiry, hire_date) VALUES
		($2,$1,'Youssef El Amrani','on-duty',$8,'+212661204418','valid',92,'2h ago',$12,
			'EMP-1001','active','youssef.elamrani@atlas-transport.ma','C','MA-C-204418','2027-05-15','2019-03-01'),
		($3,$1,'Salma Bennani','on-duty',$9,'+212662881190','valid',88,'45m ago',$12,
			'EMP-1002','active','salma.bennani@atlas-transport.ma','B','MA-B-881190','2028-01-20','2020-06-15'),
		($4,$1,'Karim Tazi','off-duty',$10,'+212670441221','expiring',74,'1d ago',$13,
			'EMP-1003','active','karim.tazi@atlas-transport.ma','C','MA-C-441221','2026-09-01','2018-11-10'),
		($5,$1,'Omar El Fassi','on-duty',$11,'+212661998877','valid',81,'3h ago',$12,
			'EMP-1004','active','omar.elfassi@atlas-transport.ma','C','MA-C-998877','2027-11-30','2021-02-01'),
		($6,$1,'Rachid Mansouri','on-duty',$8,'+212661555010','valid',85,'2h ago',$12,
			'EMP-1005','on_leave','rachid.mansouri@atlas-transport.ma','B','MA-B-555010','2027-08-12','2017-09-01'),
		($7,$1,'Fatima Zahra Benali','rest',$9,'+212662555020','valid',90,'45m ago',$12,
			'EMP-1006','active','fz.benali@atlas-transport.ma','B','MA-B-555020','2028-04-05','2022-01-15')
	`, tenant, drvYoussef, drvSalma, drvKarim, drvOmar, drvRachid, drvFZ,
		plate[veh1], plate[veh2], plate[veh3], plate[veh8], brCasa, brNorth); err != nil {
		return err
	}
	for i := 7; i <= driverCount; i++ {
		status := []string{"on-duty", "on-duty", "off-duty", "rest"}[(i-1)%4]
		license := "valid"
		if i%17 == 0 {
			license = "expiring"
		}
		name := seedDriverName(i)
		phone := fmt.Sprintf("+2126%08d", 10000000+i)
		branch := brCasa
		if i%3 == 0 {
			branch = brNorth
		}
		if err := mustExec(`
			INSERT INTO drivers (id, tenant_id, name, status, vehicle_plate, phone, license, safety, last_trip, branch_id)
			VALUES ($1,$2,$3,$4,'',$5,$6,$7,'—',$8)`,
			fmt.Sprintf("seed_drv_%d", i), tenant, name, status, phone, license, 60+(i%40), branch); err != nil {
			return err
		}
	}

	if err := mustExec(`
		INSERT INTO fleets (id, tenant_id, name, region) VALUES
		($1,$2,$3,$4),
		($5,$2,$6,$7)`,
		fleetID, tenant, "Casablanca Metro", "MA-CAS",
		fleetNorthID, "North Corridor", "MA-TNG"); err != nil {
		return err
	}

	type veh = seedVeh
	// Curated demo vehicles each have an assigned driver (incl. co-drivers on 1–2).
	// Positions sit on real Morocco hubs aligned with fleets / branches / trips.
	vehicles := []veh{
		{veh1, plate[veh1], "Renault Master", "moving", dev1, "OST-8821", "356938035643801", drvYoussef, fleetID, placeCasaCentre[0], placeCasaCentre[1], 68},
		{veh2, plate[veh2], "Iveco Daily", "moving", dev2, "OST-7710", "356938035643802", drvSalma, fleetID, placeRabatAgdal[0], placeRabatAgdal[1], 82},
		{veh3, plate[veh3], "Mercedes Actros", "idling", dev3, "OST-9002", "356938035643803", drvKarim, fleetNorthID, placeTangierMed[0] - 0.01, placeTangierMed[1] - 0.02, 0},
		{veh4, plate[veh4], "Ford Transit", "parked", dev4, "OST-4412", "356938035643804", "seed_drv_7", fleetID, placeRabatCentre[0], placeRabatCentre[1], 0},
		{veh5, plate[veh5], "Scania R450", "offline", dev5, "OST-5501", "356938035643805", "seed_drv_8", fleetID, placeMarrakech[0], placeMarrakech[1], 0},
		{veh6, plate[veh6], "Volvo FH", "maintenance", dev6, "OST-6608", "356938035643806", drvRachid, fleetID, placeCasaDC[0], placeCasaDC[1], 0},
		{veh7, plate[veh7], "Peugeot Partner", "critical", dev7, "OST-7703", "356938035643807", drvFZ, fleetID, placeCasaDC[0] + 0.008, placeCasaDC[1] + 0.01, 12},
		{veh8, plate[veh8], "MAN TGX", "moving", dev8, "OST-8809", "356938035643808", drvOmar, fleetID, placeAgadir[0], placeAgadir[1], 74},
	}

	models := []string{
		"Renault Master", "Iveco Daily", "Mercedes Actros", "Ford Transit",
		"Scania R450", "Volvo FH", "Peugeot Partner", "MAN TGX",
		"Isuzu NPR", "DAF XF",
	}
	hubs := [][2]float64{
		placeCasaCentre, placeRabatAgdal, placeTangierCity,
		placeRabatCentre, placeMarrakech, placeAgadir,
		placeCasaDC, placeKenitra,
	}
	series := []string{"A-6", "B-1", "C-16", "D-6", "A-7", "B-6", "C-1", "A-16"}
	for n := len(vehicles) + 1; n <= vehicleCount; n++ {
		vid := fmt.Sprintf("seed_veh_%d", n)
		did := fmt.Sprintf("seed_dev_%d", n)
		hub := hubs[(n-1)%len(hubs)]
		lat := hub[0] + float64((n%17)-8)*0.012
		lng := hub[1] + float64((n%13)-6)*0.012
		fleet := fleetID
		if n%3 == 0 {
			fleet = fleetNorthID
		}
		drv := fmt.Sprintf("seed_drv_%d", n)
		pl := fmt.Sprintf("%05d-%s", 20000+n, series[(n-1)%len(series)])
		imei := fmt.Sprintf("%015d", 356938035643800+n)
		vehicles = append(vehicles, veh{
			id: vid, plate: pl, model: models[(n-1)%len(models)], status: "moving",
			deviceID: did, serial: fmt.Sprintf("OST-%04d", 9000+n), imei: imei,
			driverID: drv, fleetID: fleet, lat: lat, lng: lng, speed: 40 + float64(n%50),
		})
		_ = mustExec(`UPDATE drivers SET vehicle_plate=$3 WHERE id=$1 AND tenant_id=$2 AND vehicle_plate=''`,
			drv, tenant, pl)
	}
	// Link primary plates for curated vehicles (overrides co-driver plate sharing on seed_drv_5/6).
	for _, v := range vehicles[:min(8, len(vehicles))] {
		if v.driverID == "" {
			continue
		}
		_ = mustExec(`UPDATE drivers SET vehicle_plate=$3 WHERE id=$1 AND tenant_id=$2`,
			v.driverID, tenant, v.plate)
	}
	parkedTarget := max(2, vehicleCount/20) // ~5% — 2 for 50, 25 for 500
	maintTarget := max(1, vehicleCount/50)  // ~2% — 1 for 50, 10 for 500
	applyLoadStatuses(vehicles, parkedTarget, maintTarget)

	primaryCount, secondaryCount := 0, 0
	for i, v := range vehicles {
		branchID := brCasa
		if v.fleetID == fleetNorthID {
			branchID = brNorth
		}
		if err := mustExec(`
			INSERT INTO vehicles (id, tenant_id, fleet_id, plate, model, status, device_id, driver_id, branch_id, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			v.id, tenant, v.fleetID, v.plate, v.model, v.status, v.deviceID, v.driverID, branchID, now); err != nil {
			return err
		}
		state := "online"
		switch v.status {
		case "offline":
			state = "offline"
		case "maintenance":
			state = "delayed"
		}
		// Majority on FMC130 (4G+CAN); light/coastal minority on FMB920.
		model, firmware := modelPrimary, fwPrimaryStable
		if v.id == veh7 || (i > 0 && (i+1)%50 == 7) {
			model, firmware = modelSecondary, fwSecondary
			secondaryCount++
		} else {
			primaryCount++
		}
		if err := mustExec(`
			INSERT INTO devices (id, tenant_id, imei, serial, model, vehicle_id, state, firmware, last_message_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			v.deviceID, tenant, v.imei, v.serial, model, v.id, state, firmware, now); err != nil {
			return err
		}
		// device_mappings are created via DeviceService.EnsureMapping (shared with Provision)
		// when OSTOUL_TRACCAR_API_TOKEN is set — no placeholder Traccar IDs.
		if err := mustExec(`
			INSERT INTO device_assignments (id, tenant_id, device_id, vehicle_id, assigned_at, actor_id, reason)
			VALUES ($1,$2,$3,$4,$5,'system','seed')`,
			"asg_"+v.deviceID, tenant, v.deviceID, v.id, now); err != nil {
			return err
		}
		presence, motion, override := seedPresenceMotion(v.status)
		ignition := v.status == "moving" || v.status == "idling" || v.status == "critical" || v.status == "maintenance"
		city := cityFromLatLng(v.lat, v.lng)
		fuel := 35.0 + float64(i%6)*10  // 35–85
		odo := 40000.0 + float64(i)*175 // ~40k–127k across 500
		attrMap := map[string]any{
			"city":     city,
			"fuel":     fuel,
			"odometer": odo,
		}
		var tempC, humidity *float64
		var doorOpen *bool
		if profile, ok := seedColdChainProfile(v.id); ok {
			t, h := profile.tempC, profile.humidity
			d := profile.doorOpen
			tempC, humidity, doorOpen = &t, &h, &d
			attrMap["temp"] = t
			attrMap["humidity"] = h
			attrMap["door"] = d
		}
		if hours, ok := seedEngineHours(v.id, i); ok {
			attrMap["engineHours"] = hours
		}
		if err := mustExec(`
			INSERT INTO vehicle_current_state (
				vehicle_id, tenant_id, presence, motion, lat, lng, speed_kmh, ignition, heading,
				last_event_at, last_position_at, override_status, updated_at,
				fuel_level_pct, fuel_level_updated_at,
				temp_c, temp_updated_at, humidity_pct, humidity_updated_at, door_open, door_open_updated_at,
				engine_hours, engine_hours_updated_at
			) VALUES (
				$1,$2,$3,$4,$5,$6,$7,$8,90,$9,$9,$10,$11,
				$12,$9,
				$13,$14,$15,$16,$17,$18,
				$19,$20
			)`,
			v.id, tenant, presence, motion, v.lat, v.lng, v.speed, ignition,
			now, override, now,
			fuel,
			tempC, nullableTime(tempC != nil, now), humidity, nullableTime(humidity != nil, now), doorOpen, nullableTime(doorOpen != nil, now),
			nullableFloat(attrMap, "engineHours"), nullableTime(attrMap["engineHours"] != nil, now),
		); err != nil {
			return err
		}
		attrs, err := json.Marshal(attrMap)
		if err != nil {
			return err
		}
		recordedAt := now
		if v.status == "offline" {
			recordedAt = now.Add(-20 * time.Minute)
		} else if i == 3 {
			recordedAt = now.Add(-5 * time.Minute)
		}
		posIgnition := v.status == "moving" || v.status == "idling" || v.status == "critical"
		if err := mustExec(`
			INSERT INTO positions (id, tenant_id, device_id, vehicle_id, lat, lng, speed_kmh, heading, altitude_m, ignition, recorded_at, received_at, attributes)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,40,$9,$10,$11,$12::jsonb)`,
			"seed_pos_"+v.id, tenant, v.deviceID, v.id, v.lat, v.lng, v.speed, 90.0, posIgnition, recordedAt, now, string(attrs)); err != nil {
			return err
		}
	}

	casaCount, northCount := 0, 0
	for _, v := range vehicles {
		if v.fleetID == fleetNorthID {
			northCount++
		} else {
			casaCount++
		}
	}
	if err := mustExec(`
		UPDATE vehicle_classes SET vehicle_count=$2 WHERE id=$1`, clsVan, vehicleCount/3); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE vehicle_classes SET vehicle_count=$2 WHERE id=$1`, clsReefer, vehicleCount/10); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE vehicle_classes SET vehicle_count=$2 WHERE id=$1`, clsHeavy, vehicleCount-vehicleCount/3-vehicleCount/10); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE vehicle_groups SET vehicle_count=$2 WHERE id=$1`, grpCasa, casaCount*2/3); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE vehicle_groups SET vehicle_count=$2 WHERE id=$1`, grpCoastal, casaCount-casaCount*2/3); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE vehicle_groups SET vehicle_count=$2 WHERE id=$1`, grpNorth, northCount); err != nil {
		return err
	}
	// Geofences aligned with Casa DC / Port Tanger Med (real coords).
	// Includes a polygon yard so map draw/edit has a non-circle fixture (I4).
	if err := mustExec(`
		INSERT INTO geofences (id, tenant_id, name, shape, active, center_lat, center_lng, radius_m, ring)
		VALUES
		($2,$1,'Casablanca DC','circle',true,$5,$6,1500,'[]'::jsonb),
		($3,$1,'Port Tanger Med','circle',true,$7,$8,2000,'[]'::jsonb),
		($4,$1,'Casa Yard','polygon',true,$9,$10,NULL,
		 '[{"lat":33.582,"lng":-7.640},{"lat":33.582,"lng":-7.625},{"lat":33.596,"lng":-7.625},{"lat":33.596,"lng":-7.640}]'::jsonb)
	`, tenant, gfCasa, gfPort, gfYard,
		placeCasaDC[0], placeCasaDC[1],
		placeTangierMed[0], placeTangierMed[1],
		placeCasaDC[0], placeCasaDC[1]); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO vehicle_geofence_state (tenant_id, vehicle_id, geofence_id, inside, updated_at) VALUES
		($1,$2,$3,true,$4),
		($1,$5,$3,true,$4),
		($1,$6,$3,true,$4),
		($1,$7,$8,true,$4),
		($1,$2,$9,true,$4)
	`, tenant, veh1, gfCasa, now, veh6, veh7, veh3, gfPort, gfYard); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO geofence_events (id, tenant_id, geofence_id, vehicle_id, event_type, occurred_at) VALUES
		('seed_gfe_1',$1,$2,$3,'entered',$4),
		('seed_gfe_2',$1,$2,$5,'entered',$6),
		('seed_gfe_3',$1,$7,$8,'entered',$9),
		('seed_gfe_4',$1,$10,$3,'exited',$11)
	`, tenant, gfCasa, veh1, now.Add(-90*time.Minute),
		veh7, now.Add(-40*time.Minute),
		gfPort, veh3, now.Add(-3*time.Hour),
		gfYard, now.Add(-70*time.Minute)); err != nil {
		return err
	}

	// Trips share driver_id with the assigned vehicle driver.
	tripStart := now.Add(-2 * time.Hour)
	tripEarlier := now.Add(-8 * time.Hour)
	if err := mustExec(`
		INSERT INTO trips (id, tenant_id, vehicle_id, driver_id, status, started_at, ended_at, distance_km) VALUES
		('seed_trip_1',$1,$2,$3,'active',$4,NULL,42.5),
		('seed_trip_2',$1,$5,$6,'active',$4,NULL,88.0),
		('seed_trip_3',$1,$7,$8,'completed',$9,$4,210.4)
	`, tenant, veh1, drvYoussef, tripStart, veh2, drvSalma, veh8, drvOmar, tripEarlier); err != nil {
		return err
	}

	// Breadcrumb polylines along real A1 / A7 corridors (I3).
	byID := map[string]veh{}
	for _, v := range vehicles {
		byID[v.id] = v
	}
	routes := []struct {
		tripID      string
		v           veh
		from, to    time.Time
		n           int
		path        [][2]float64
		syncLivePos bool
	}{
		{"seed_trip_1", byID[veh1], tripStart, now, 12, routeCasaToRabat(), true},                // A1 Casa → Rabat
		{"seed_trip_2", byID[veh2], tripStart, now, 14, routeRabatToTangier(), true},             // A1 Rabat → Tangier
		{"seed_trip_3", byID[veh8], tripEarlier, tripStart, 14, routeAgadirToMarrakech(), false}, // A7 Agadir → Marrakech
	}
	for _, rt := range routes {
		dist := pathDistanceKm(rt.path)
		if err := insertTripBreadcrumbs(mustExec, tenant, rt.tripID, rt.v.id, rt.v.deviceID, rt.v.speed, rt.from, rt.to, rt.n, rt.path, rt.syncLivePos); err != nil {
			return err
		}
		if err := mustExec(`UPDATE trips SET distance_km=$2 WHERE id=$1`, rt.tripID, dist); err != nil {
			return err
		}
	}

	ackAt := now.Add(-2 * time.Minute)
	resAt := now.Add(-1 * time.Minute)
	if err := mustExec(`
		INSERT INTO alerts (id, tenant_id, severity, type, vehicle_id, status, assigned_to, created_at,
			acknowledged_at, resolved_at, acknowledged_by, resolved_by) VALUES
		('seed_al_1',$1,'critical','harsh_braking',$2,'active','dispatcher@atlas-transport.ma',$3,NULL,NULL,'',''),
		('seed_al_2',$1,'warning','overspeed',$4,'active','ops@atlas-transport.ma',$5,NULL,NULL,'',''),
		('seed_al_3',$1,'warning','idle_timeout',$6,'acknowledged','dispatcher@atlas-transport.ma',$7,$8,NULL,'dispatcher@atlas-transport.ma',''),
		('seed_al_4',$1,'info','ignition_on',$9,'resolved','',$10,$11,$12,'dispatcher@atlas-transport.ma','dispatcher@atlas-transport.ma'),
		('seed_al_5',$1,'critical','power_disconnect',$13,'active','ops@atlas-transport.ma',$14,NULL,NULL,'',''),
		('seed_al_6',$1,'info','geofence_enter',$15,'active','dispatcher@atlas-transport.ma',$16,NULL,NULL,'',''),
		('seed_al_7',$1,'info','geofence_exit',$17,'resolved','',$18,$19,$20,'dispatcher@atlas-transport.ma','dispatcher@atlas-transport.ma')
	`, tenant,
		veh7, now.Add(-1*time.Minute),
		veh2, now.Add(-2*time.Minute),
		veh3, now.Add(-3*time.Minute), ackAt,
		veh1, now.Add(-4*time.Minute), ackAt, resAt,
		veh5, now.Add(-5*time.Minute),
		veh1, now.Add(-90*time.Minute),
		veh1, now.Add(-70*time.Minute), ackAt, resAt); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO alert_rules (id, tenant_id, name, rule_type, threshold, active) VALUES
		('seed_rule_1',$1,'City overspeed','overspeed',90,true),
		('seed_rule_2',$1,'Idle watch','idle_timeout',15,true),
		('seed_rule_3',$1,'Harsh braking','harsh_braking',1,true)
	`, tenant); err != nil {
		return err
	}

	// Assets: assigned_vehicle is plate; site names match sites.name exactly.
	if err := mustExec(`
		INSERT INTO assets (id, tenant_id, name, type, plate, assigned_vehicle, site, status) VALUES
		('seed_ast_1',$1,'Reefer Unit A','trailer','TRL-100',$2,'Casablanca DC','active'),
		('seed_ast_2',$1,'Liftgate Kit','equipment','','','Rabat Hub','idle'),
		('seed_ast_3',$1,'Spare Dolly','dolly','','','Tangier Med','maintenance')
	`, tenant, plate[veh1]); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO co_driver_pairs (id, tenant_id, primary_driver, co_driver, vehicle, effective_from, effective_to, status) VALUES
		('seed_pair_1',$1,'Youssef El Amrani','Rachid Mansouri',$2,'2026-01-01','','active'),
		('seed_pair_2',$1,'Salma Bennani','Fatima Zahra Benali',$3,'2026-06-01','2026-12-31','scheduled')
	`, tenant, plate[veh1], plate[veh2]); err != nil {
		return err
	}

	// Work orders for vehicles currently in maintenance / offline / critical.
	if err := mustExec(`
		INSERT INTO maintenance_vendors (id, tenant_id, name, contact, phone, email, address, notes, created_at, updated_at) VALUES
		($2,$1,'Workshop Casa','Amine Garage','+212522111000','workshop.casa@atlas-transport.ma',
		 'Bd Zerktouni, Ain Sebaa, Casablanca','Primary Casa metro workshop',$4,$4),
		($3,$1,'North Depot Service','Karim Port Shop','+212539222000','workshop.north@atlas-transport.ma',
		 'Port Tanger Med, Ksar Sghir','Tangier Med heavy service',$4,$4)
	`, tenant, vendorCasa, vendorNorth, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO maintenance_templates (id, tenant_id, name, service_type, priority, interval_days, interval_km,
			default_vendor_id, notes, active, created_at, updated_at) VALUES
		($2,$1,'Preventive 10k','Preventive service','High',90,10000,$4,'Standard fleet PM',$5,$6,$6),
		($3,$1,'Brake inspection','Brake inspection','High',180,25000,$4,'Pad + rotor check',$5,$6,$6)
	`, tenant, tplPrevent, tplBrake, vendorCasa, true, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO work_orders (id, tenant_id, vehicle, type, priority, due, assignee, status, cost,
			vendor_id, template_id, approval_status, vehicle_id) VALUES
		('seed_wo_1',$1,$2,'Preventive service','High','2026-07-28','Workshop Casa','scheduled','2,400',
		 $5,$6,'approved',$7),
		('seed_wo_2',$1,$3,'Battery replace','Medium','2026-08-02','North Depot','due-soon','850',
		 $8,'','pending_approval',$9),
		('seed_wo_3',$1,$4,'Brake inspection','High','2026-07-26','Workshop Casa','in-progress','1,200',
		 $5,$10,'approved',$11)
	`, tenant, plate[veh6], plate[veh5], plate[veh7],
		vendorCasa, tplPrevent, veh6,
		vendorNorth, veh5,
		tplBrake, veh7); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO work_order_lines (id, tenant_id, work_order_id, kind, description, quantity, unit_cost, currency, created_at) VALUES
		('seed_wol_1',$1,'seed_wo_1','labour','Preventive labour',3,400,'MAD',$2),
		('seed_wol_2',$1,'seed_wo_1','parts','Oil + filters kit',1,1200,'MAD',$2),
		('seed_wol_3',$1,'seed_wo_3','parts','Brake pads (axle)',1,650,'MAD',$2),
		('seed_wol_4',$1,'seed_wo_3','labour','Brake inspection labour',2,275,'MAD',$2)
	`, tenant, now); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO compliance_doc_types (id, tenant_id, name, entity_type, required, notes, created_at, updated_at) VALUES
		('seed_cdt_1',$1,'Registration','vehicle',true,'Carte grise',$2,$2),
		('seed_cdt_2',$1,'License C','driver',true,'Permis poids lourd',$2,$2),
		('seed_cdt_3',$1,'Technical inspection','vehicle',true,'Visite technique',$2,$2)
	`, tenant, now); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO compliance_docs (id, tenant_id, entity, entity_type, doc, expiry, status, doc_type_id, verification_status) VALUES
		('seed_cd_1',$1,$2,'vehicle','Registration','2027-03','valid','seed_cdt_1','verified'),
		('seed_cd_2',$1,'Youssef El Amrani','driver','License C','2027-05','valid','seed_cdt_2','verified'),
		('seed_cd_3',$1,$3,'vehicle','Technical inspection','2026-08','expiring','seed_cdt_3','unverified'),
		('seed_cd_4',$1,'Karim Tazi','driver','License C','2026-09','expiring','seed_cdt_2','unverified')
	`, tenant, plate[veh1], plate[veh3]); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO maintenance_reminder_settings (tenant_id, days_before, recipients, active, updated_at) VALUES
		($1,7,ARRAY['ops@atlas-transport.ma','dispatcher@atlas-transport.ma'],true,$2)
		ON CONFLICT (tenant_id) DO UPDATE SET
			days_before=EXCLUDED.days_before, recipients=EXCLUDED.recipients,
			active=EXCLUDED.active, updated_at=EXCLUDED.updated_at`,
		tenant, now); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO driver_documents (id, tenant_id, driver_id, kind, label, expiry, original_name, notes, created_at) VALUES
		('seed_ddoc_1',$1,$2,'licence','Permis C scan','2027-05-15','permis-youssef.pdf','Primary licence copy',$5),
		('seed_ddoc_2',$1,$2,'medical','Medical fitness','2026-10-01','medical-youssef.pdf','Annual medical',$5),
		('seed_ddoc_3',$1,$4,'licence','Permis C scan','2026-09-01','permis-karim.pdf','Expiring soon',$5),
		('seed_ddoc_4',$1,$3,'id_card','CNIE','2029-01-01','cnie-salma.pdf','',$5)
	`, tenant, drvYoussef, drvSalma, drvKarim, now); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO driver_training (id, tenant_id, driver_id, course_name, provider, completed_at, expires_at, notes, created_at, updated_at) VALUES
		('seed_dtrn_1',$1,$2,'Defensive driving','ONCF Academy','2025-06-12','2027-06-12','Certificate on file',$5,$5),
		('seed_dtrn_2',$1,$2,'ADR awareness','Atlas Safety','2024-11-01','2026-11-01','Hazardous goods awareness',$5,$5),
		('seed_dtrn_3',$1,$4,'Defensive driving','ONCF Academy','2024-02-20','2026-02-20','Renewal due',$5,$5),
		('seed_dtrn_4',$1,$3,'Customer service','Atlas HR','2025-01-15','','',$5,$5)
	`, tenant, drvYoussef, drvOmar, drvKarim, now); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO driver_incidents (id, tenant_id, driver_id, occurred_at, severity, category, description, status, notes, created_at, updated_at) VALUES
		('seed_dinc_1',$1,$2,'2026-07-02','low','near_miss','Minor curb strike at Tangier Med gate','closed','No injury; coached',$4,$4),
		('seed_dinc_2',$1,$3,'2026-05-18','medium','policy','Late DVIR submission before Casa run','open','Follow up with dispatcher',$4,$4)
	`, tenant, drvKarim, drvYoussef, now); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO driver_reminder_settings (tenant_id, days_before, recipients, active, updated_at) VALUES
		($1,30,ARRAY['ops@atlas-transport.ma','hr@atlas-transport.ma'],true,$2)
		ON CONFLICT (tenant_id) DO UPDATE SET
			days_before=EXCLUDED.days_before, recipients=EXCLUDED.recipients,
			active=EXCLUDED.active, updated_at=EXCLUDED.updated_at`,
		tenant, now); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO ifta_crossings (id, tenant_id, plate, from_juris, to_juris, date, odo) VALUES
		('seed_ifta_1',$1,$2,'MA-CAS','MA-AGD','2026-07-25','210442'),
		('seed_ifta_2',$1,$3,'MA-RBA','MA-KEN','2026-07-24','88210')
	`, tenant, plate[veh8], plate[veh2]); err != nil {
		return err
	}

	// OTA targets match device model counts.
	if err := mustExec(`
		INSERT INTO ota_campaigns (id, tenant_id, name, model, firmware, targets, progress, success, failed, status, created_by) VALUES
		('seed_ota_1',$1,'July FMC130 rollout',$2,$3,$4,55,3,1,'running','Amine Kaabouch'),
		('seed_ota_2',$1,'FMB920 baseline',$5,$6,$7,100,1,0,'completed','System')
	`, tenant, modelPrimary, fwPrimaryStaged, primaryCount, modelSecondary, fwSecondary, secondaryCount); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO webhooks (id, tenant_id, name, endpoint, events, active, success_rate, last_delivery, deliveries) VALUES
		('seed_wh_1',$1,'Dispatch Slack','https://hooks.example/slack','alert.created,trip.ended,geofence.entered,geofence.exited,overspeed.detected',true,99.2,'2m ago',1280),
		('seed_wh_2',$1,'ERP Sync','https://erp.example/ostoul','vehicle.updated,geofence.entered',true,97.5,'11m ago',440)
	`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO api_keys (id, tenant_id, name, prefix, scopes, created, last_used, status) VALUES
		('seed_key_1',$1,'Ingest','ost_live_ab','positions:write','2026-01-12','2m ago','active'),
		('seed_key_2',$1,'Reports','ost_live_cd','trips:read,alerts:read','2026-03-01','1d ago','active')
	`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO audit_entries (id, tenant_id, actor, action, entity, time, ip) VALUES
		('seed_aud_1',$1,'dispatcher@atlas-transport.ma','alert.acknowledge','seed_al_3','10m ago','41.140.1.22'),
		('seed_aud_2',$1,'ops@atlas-transport.ma','vehicle.update',$2,'1h ago','41.140.1.30'),
		('seed_aud_3',$1,'dispatcher@atlas-transport.ma','driver.assign',$3,'2h ago','41.140.1.22')
	`, tenant, veh1, drvYoussef); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO feature_flags (id, tenant_id, name, env, enabled, rollout_pct, owner, updated) VALUES
		('seed_ff_1',$1,'live-map-heatmap','prod',true,100,'platform','2026-07-01'),
		('seed_ff_2',$1,'ota-auto-retry','prod',false,25,'devices','2026-07-20'),
		('seed_ff_3',$1,'ota.enabled','prod',true,100,'platform','2026-08-01'),
		('seed_ff_4',$1,'experimental.ws_fleet','prod',true,100,'platform','2026-08-01')
	`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO gdpr_requests (id, tenant_id, type, subject, status, requested, due) VALUES
		('seed_gdpr_1',$1,'export','driver:seed_drv_1','queued','2026-07-20','2026-07-27'),
		('seed_gdpr_2',$1,'deletion','user:finance@atlas-transport.ma','queued','2026-07-24','2026-08-01')
	`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO sso_connections (id, tenant_id, name, protocol, status, domain, last_sync, metadata_url) VALUES
		('seed_sso_1',$1,'Atlas Entra ID','oidc','active','atlas-transport.ma','1h ago','https://login.microsoftonline.com/common/v2.0/.well-known/openid-configuration'),
		('seed_sso_2',$1,'Partner SAML','saml','disabled','partners.ma','—','')
	`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		UPDATE tenants SET
			report_header = 'Atlas Transport — Casablanca & Tangier Med operations',
			report_footer = 'Confidential · Atlas Transport SARL · atlas-transport.ma · +212 522 00 00 00'
		WHERE id = $1`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO saved_list_views
			(id, tenant_id, user_id, view_key, name, query, filters, hidden_columns, created_at, updated_at) VALUES
		('seed_sv_1',$1,'user_admin','vehicles','Casa active','',
			'{"status":"active","branchId":"seed_br_casa"}'::jsonb,'[]'::jsonb,$2,$2),
		('seed_sv_2',$1,'user_admin','jobs','Open dispatch','',
			'{"status":"assigned"}'::jsonb,'["created"]'::jsonb,$2,$2),
		('seed_sv_3',$1,'user_dispatcher','vehicles','North fleet','',
			'{"branchId":"seed_br_north"}'::jsonb,'[]'::jsonb,$2,$2)
	`, tenant, now); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO tenant_retention_settings (tenant_id, retention_days, legal_hold, updated_at) VALUES
		($1, 90, false, $2)
		ON CONFLICT (tenant_id) DO UPDATE SET
			retention_days=EXCLUDED.retention_days,
			legal_hold=EXCLUDED.legal_hold,
			updated_at=EXCLUDED.updated_at`,
		tenant, now); err != nil {
		return err
	}

	if err := seedDailyOps(mustExec, tenant, now, drvYoussef, drvSalma, drvKarim, drvRachid, veh1, veh2, veh6, veh8, brCasa, brNorth,
		siteCasa, siteTangier, siteRabat, siteSidiM, siteKenitra, siteAgadir,
		dev1, dev5, dev7); err != nil {
		return err
	}

	// Soft-deleted demo vehicle for Admin restore (O11) — not linked to live ops rows.
	return mustExec(`
		INSERT INTO vehicles (id, tenant_id, fleet_id, plate, model, status, device_id, driver_id, updated_at, deleted_at, branch_id)
		VALUES ('seed_veh_deleted',$1,$2,'99999-Z-1','Demo Soft-Delete','offline','','',$3,$3,$4)
		ON CONFLICT (id) DO UPDATE SET deleted_at=EXCLUDED.deleted_at, updated_at=EXCLUDED.updated_at`,
		tenant, fleetID, now, brCasa)
}

// seedDailyOps inserts dispatch + field-ops demo rows tied to curated seed_* entities.
func seedDailyOps(
	mustExec func(string, ...any) error,
	tenant string,
	now time.Time,
	drvYoussef, drvSalma, drvKarim, drvRachid, veh1, veh2, veh6, veh8 string,
	brCasa, brNorth, siteCasa, siteTangier, siteRabat, siteSidiM, siteKenitra, siteAgadir string,
	dev1, dev5, dev7 string,
) error {
	const (
		jobAssigned   = "seed_job_1"
		jobUnassigned = "seed_job_2"
		jobActive     = "seed_job_3"
		jobLate       = "seed_job_4"
		astTrailer    = "seed_ast_1"
		passHash      = "$2a$10$TLTrwUuv7FeKDHFE8mQby.CU1I12jarBrpNS2pTfrDAnHfonPZhHu" // password
	)

	// Driver login linked to Youssef (My Jobs / Inbox).
	if err := mustExec(`
		INSERT INTO users (id, email, name, password_hash, status, driver_id) VALUES
		('user_driver','driver@atlas-transport.ma','Youssef El Amrani',$1,'active',$2)
		ON CONFLICT (id) DO UPDATE SET
			email=EXCLUDED.email, name=EXCLUDED.name, password_hash=EXCLUDED.password_hash,
			status=EXCLUDED.status, driver_id=EXCLUDED.driver_id`,
		passHash, drvYoussef); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO tenant_memberships (tenant_id, user_id, role) VALUES
		($1,'user_driver','Driver')
		ON CONFLICT DO NOTHING`, tenant); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active) VALUES
		('user_driver',$1,'user_driver','Youssef El Amrani','driver@atlas-transport.ma','Driver','active',false,'now')
		ON CONFLICT (id) DO UPDATE SET
			user_id=EXCLUDED.user_id, name=EXCLUDED.name, email=EXCLUDED.email, role=EXCLUDED.role, status=EXCLUDED.status`,
		tenant); err != nil {
		return err
	}

	// Branch memberships: viewer scoped to Casa; dispatcher + ops on both; driver on Casa.
	if err := mustExec(`
		INSERT INTO branch_members (tenant_id, branch_id, user_id, created_at) VALUES
		($1,$2,'user_dispatcher',$4),
		($1,$3,'user_dispatcher',$4),
		($1,$2,'user_ops',$4),
		($1,$3,'user_ops',$4),
		($1,$2,'user_viewer',$4),
		($1,$2,'user_driver',$4)
	`, tenant, brCasa, brNorth, now); err != nil {
		return err
	}

	if err := mustExec(`
		UPDATE vehicles SET hitch_asset_id=$3, updated_at=$4
		WHERE id=$1 AND tenant_id=$2`, veh1, tenant, astTrailer, now); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO driver_shifts (id, tenant_id, driver_id, start_at, end_at, status, notes) VALUES
		('seed_shift_1',$1,$2,$3,$4,'available','Day shift — Casa metro'),
		('seed_shift_2',$1,$5,$6,$7,'available','Earlier window (ended)')`,
		tenant, drvYoussef, now.Add(-2*time.Hour), now.Add(6*time.Hour),
		drvSalma, now.Add(-10*time.Hour), now.Add(-2*time.Hour)); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO jobs (id, tenant_id, reference, customer_name, priority, status, vehicle_id, driver_id, asset_id,
			notes, created_by, scheduled_start, scheduled_end, created_at, updated_at, branch_id) VALUES
		($2,$1,'JOB-1001','Marjane Casa','High','assigned',$3,$4,$5,
			'Demo assigned job with hitch — Casa DC → Marjane Californie','seed',$6,$7,$8,$8,$9),
		($10,$1,'JOB-1002','Carrefour Rabat','Medium','unassigned','','','',
			'Demo unassigned job — Rabat Hub pickup','seed',$11,$12,$8,$8,$9),
		($13,$1,'JOB-1003','Port Tanger Med','High','in_progress',$14,$15,'',
			'Demo in-progress job — Tangier city → Port Med','seed',$16,$17,$8,$8,$18),
		($19,$1,'JOB-1004','Late drop Casa','High','assigned',$20,$21,'',
			'Demo late stop for exceptions board — Sidi Maarouf','seed',$22,$23,$8,$8,$9)`,
		tenant,
		jobAssigned, veh1, drvYoussef, astTrailer, now.Add(1*time.Hour), now.Add(6*time.Hour), now, brCasa,
		jobUnassigned, now.Add(2*time.Hour), now.Add(8*time.Hour),
		jobActive, "seed_veh_3", drvKarim, now.Add(-1*time.Hour), now.Add(4*time.Hour), brNorth,
		jobLate, "seed_veh_7", "seed_drv_6", now.Add(-2*time.Hour), now.Add(1*time.Hour)); err != nil {
		return err
	}

	if err := mustExec(`
		UPDATE vehicles SET payload_capacity_kg = CASE id
			WHEN $2 THEN 3500
			WHEN $3 THEN 2500
			WHEN $4 THEN 18000
			ELSE COALESCE(payload_capacity_kg, 0)
		END
		WHERE tenant_id=$1 AND id IN ($2,$3,$4)`,
		tenant, veh1, veh2, "seed_veh_3"); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO job_templates (id, tenant_id, name, customer_name, priority, notes, branch_id,
			required_payload_kg, required_license_class, stops_json, active, created_at, updated_at) VALUES
		('seed_jtpl_1',$1,'Casa DC → Marjane','Marjane Casa','High','Standard retail delivery',$2,
			1200,'C',
			'[{"seq":0,"kind":"pickup","address":"Casablanca DC — Ain Sebaa","lat":33.605,"lng":-7.527},{"seq":1,"kind":"delivery","address":"Marjane Californie","lat":33.565,"lng":-7.645}]'::jsonb,
			true,$3,$3),
		('seed_jtpl_2',$1,'Rabat Hub milk run','Carrefour Rabat','Medium','Recurring Rabat loop',$2,
			800,'B',
			'[{"seq":0,"kind":"pickup","address":"Rabat Hub — Agdal","lat":34.001,"lng":-6.85},{"seq":1,"kind":"delivery","address":"Carrefour Agdal","lat":34.005,"lng":-6.855}]'::jsonb,
			true,$3,$3)
	`, tenant, brCasa, now); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO job_recurring_schedules (id, tenant_id, template_id, name, interval_days, next_run_at, active, created_at, updated_at) VALUES
		('seed_jrsc_1',$1,'seed_jtpl_2','Weekly Rabat milk run',7,$2,true,$3,$3)
	`, tenant, now.Add(24*time.Hour), now); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO job_failure_reasons (id, tenant_id, code, label, active, created_at, updated_at) VALUES
		('seed_jfr_1',$1,'customer_absent','Customer absent / refused delivery',true,$2,$2),
		('seed_jfr_2',$1,'vehicle_breakdown','Vehicle breakdown en route',true,$2,$2),
		('seed_jfr_3',$1,'access_denied','Site access denied',true,$2,$2)
	`, tenant, now); err != nil {
		return err
	}

	if err := mustExec(`
		UPDATE jobs SET required_payload_kg=1200, required_license_class='C', template_id='seed_jtpl_1'
		WHERE id=$1 AND tenant_id=$2`,
		jobAssigned, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO job_stops (id, tenant_id, job_id, seq, kind, address, site_id, lat, lng, window_start, window_end, status) VALUES
		('seed_jstop_1a',$1,$2,0,'pickup','Casablanca DC — Ain Sebaa',$3,$4,$5,$6,$7,'pending'),
		('seed_jstop_1b',$1,$2,1,'delivery','Marjane Californie','',$8,$9,$10,$11,'pending'),
		('seed_jstop_2a',$1,$12,0,'pickup','Rabat Hub — Agdal',$13,$14,$15,$16,$17,'pending'),
		('seed_jstop_2b',$1,$12,1,'delivery','Carrefour Agdal','',$18,$19,$20,$21,'pending'),
		('seed_jstop_3a',$1,$22,0,'pickup','Tangier city yard','',$23,$24,$25,$26,'arrived'),
		('seed_jstop_3b',$1,$22,1,'delivery','Port Tanger Med',$27,$28,$29,$30,$31,'pending'),
		('seed_jstop_4a',$1,$32,0,'delivery','Sidi Maarouf Hub',$33,$34,$35,$36,$37,'pending')`,
		tenant,
		jobAssigned, siteCasa, placeCasaDC[0], placeCasaDC[1], now.Add(1*time.Hour), now.Add(2*time.Hour),
		placeMarjaneCalifornie[0], placeMarjaneCalifornie[1], now.Add(3*time.Hour), now.Add(5*time.Hour),
		jobUnassigned, siteRabat, placeRabatAgdal[0], placeRabatAgdal[1], now.Add(2*time.Hour), now.Add(3*time.Hour),
		placeRabatCentre[0], placeRabatCentre[1], now.Add(4*time.Hour), now.Add(6*time.Hour),
		jobActive, placeTangierCity[0], placeTangierCity[1], now.Add(-30*time.Minute), now.Add(30*time.Minute),
		siteTangier, placeTangierMed[0], placeTangierMed[1], now.Add(1*time.Hour), now.Add(3*time.Hour),
		jobLate, siteSidiM, placeSidiMaarouf[0], placeSidiMaarouf[1], now.Add(-3*time.Hour), now.Add(-30*time.Minute)); err != nil {
		return err
	}

	if err := mustExec(`
		UPDATE job_stops SET arrived_at=$3 WHERE id='seed_jstop_3a' AND tenant_id=$1 AND job_id=$2`,
		tenant, jobActive, now.Add(-20*time.Minute)); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO job_events (id, tenant_id, job_id, stop_id, type, actor_id, payload, at) VALUES
		('seed_jevt_1',$1,$2,'','job.created','seed','{"reference":"JOB-1001"}'::jsonb,$3),
		('seed_jevt_2',$1,$2,'','job.assigned','seed','{"vehicleId":"seed_veh_1","driverId":"seed_drv_1"}'::jsonb,$3),
		('seed_jevt_3',$1,$4,'seed_jstop_3a','stop.arrived','seed','{}'::jsonb,$5),
		('seed_jevt_4',$1,$6,'','job.assigned','seed','{"vehicleId":"seed_veh_7","driverId":"seed_drv_6"}'::jsonb,$3),
		('seed_jevt_5',$1,$4,'','job.assigned','seed','{"vehicleId":"seed_veh_3","driverId":"seed_drv_3"}'::jsonb,$3)`,
		tenant, jobAssigned, now.Add(-10*time.Minute), jobActive, now.Add(-20*time.Minute), jobLate); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO driver_messages (id, tenant_id, driver_id, body, channel, status, created_by, created_at, job_id, direction) VALUES
		('seed_msg_1',$1,$2,'Please confirm ETA at Marjane Californie.','log','recorded','user_dispatcher',$3,$4,'to_driver'),
		('seed_msg_2',$1,$2,'On site in ~20 min.','log','recorded','user_driver',$5,$4,'from_driver'),
		('seed_msg_3',$1,$6,'Gate code for Port Tanger Med is 4419.','log','recorded','user_dispatcher',$3,$7,'to_driver')`,
		tenant, drvYoussef, now.Add(-25*time.Minute), jobAssigned, now.Add(-20*time.Minute),
		drvKarim, jobActive); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO fuel_logs (id, tenant_id, vehicle_id, job_id, liters, cost_mad, odometer, notes, logged_by, logged_at, variance_l, variance_tip) VALUES
		('seed_fuel_1',$1,$2,$3,62.5,780,40120,'Seed refill near Casa DC','user_driver',$4,4.2,'4.2 L above last trip fuel used (58.3 L)'),
		('seed_fuel_2',$1,$5,'',48.0,600,88250,'A7 Agadir corridor top-up','seed',$6,NULL,'')`,
		tenant, veh1, jobAssigned, now.Add(-40*time.Minute), veh8, now.Add(-5*time.Hour)); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO dvir_templates (id, tenant_id, name, items, active) VALUES
		('dvir_tpl_demo',$1,'Pre-trip standard','["Lights","Tires","Brakes","Mirrors","Horn","Fluid levels"]'::jsonb,true)
		ON CONFLICT (id) DO NOTHING`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO dvir_submissions (id, tenant_id, vehicle_id, driver_id, template_id, status, notes, blocks_dispatch, submitted_at) VALUES
		('seed_dvir_ok',$1,$2,$3,'dvir_tpl_demo','passed','Pre-trip clear',false,$4),
		('seed_dvir_oos',$1,$5,$6,'dvir_tpl_demo','failed','Brake issue — OOS',true,$7)`,
		tenant, veh1, drvYoussef, now.Add(-90*time.Minute),
		veh6, drvRachid, now.Add(-3*time.Hour)); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO dvir_defects (id, tenant_id, submission_id, item, severity, notes) VALUES
		('seed_dvir_def_1',$1,'seed_dvir_oos','Brakes','out_of_service','Soft pedal')`,
		tenant); err != nil {
		return err
	}

	if err := mustExec(`
		UPDATE work_orders SET blocks_dispatch=false, odometer_due=45000, meter_interval_km=10000
		WHERE id='seed_wo_1' AND tenant_id=$1`, tenant); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO notifications (id, tenant_id, user_id, title, body, source_type, source_id, read_at, created_at) VALUES
		('seed_ntf_1',$1,'user_dispatcher','Late stop','JOB-1004 delivery window passed at Sidi Maarouf','job.late','seed_jstop_4a',NULL,$2),
		('seed_ntf_2',$1,'user_driver','New assignment','JOB-1001 assigned to you','job.assigned',$3,NULL,$2)`,
		tenant, now.Add(-5*time.Minute), jobAssigned); err != nil {
		return err
	}

	// --- Field ops O1–O3: inventory, warranty/RMA, support tickets ---
	// Spare stock mirrors receive→find-or-provision: each shelf unit has an unassigned device.
	stockDev1, stockDev2, stockDev3, stockDev5, stockDev6 :=
		"seed_dev_stock_1", "seed_dev_stock_2", "seed_dev_stock_3", "seed_dev_stock_5", "seed_dev_stock_6"
	if err := mustExec(`
		INSERT INTO devices (id, tenant_id, imei, serial, model, vehicle_id, state, firmware, last_message_at) VALUES
		($1,$2,'356938035650001','TLK-STOCK-1001','FMC130','','unassigned','',$7),
		($3,$2,'356938035650002','TLK-STOCK-1002','FMC130','','unassigned','',$7),
		($4,$2,'356938035650003','TLK-STOCK-2001','FMB920','','unassigned','',$7),
		($5,$2,'356938035650004','TLK-STOCK-3001','FMC130','','unassigned','',$7),
		($6,$2,'356938035650005','TLK-STOCK-4001','FMC130','','unassigned','',$7)
	`, stockDev1, tenant, stockDev2, stockDev3, stockDev5, stockDev6, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO hardware_stock_items (id, tenant_id, site_id, sku, model, serial, imei, status, device_id, vehicle_id, notes, created_at, updated_at) VALUES
		('seed_hwi_1',$1,$2,'FMC130','FMC130','TLK-STOCK-1001','356938035650001','in_stock',$10,NULL,'Spare FMC130 at Casa DC',$8,$8),
		('seed_hwi_2',$1,$2,'FMC130','FMC130','TLK-STOCK-1002','356938035650002','reserved',$11,NULL,'Reserved for new Ford Transit',$8,$8),
		('seed_hwi_3',$1,$3,'FMB920','FMB920','TLK-STOCK-2001','356938035650003','in_stock',$12,NULL,'Port Med spare FMB920',$8,$8),
		('seed_hwi_4',$1,$4,'FMC130','FMC130','OST-8821','356938035643801','assigned',$5,$6,'Installed on seed_veh_1',$8,$8),
		('seed_hwi_5',$1,$7,'FMC130','FMC130','TLK-STOCK-3001','356938035650004','in_stock',$13,NULL,'Agadir yard spare',$8,$8),
		('seed_hwi_6',$1,$9,'FMC130','FMC130','TLK-STOCK-4001','356938035650005','in_stock',$14,NULL,'Kenitra staging spare',$8,$8)
	`, tenant, siteCasa, siteTangier, siteCasa, dev1, veh1, siteAgadir, now, siteKenitra,
		stockDev1, stockDev2, stockDev3, stockDev5, stockDev6); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE hardware_stock_items SET reserved_for='Ford Transit install' WHERE id='seed_hwi_2'
	`); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO hardware_stock_sims (id, tenant_id, site_id, iccid, msisdn, carrier, status, item_id, device_id, notes, created_at, updated_at) VALUES
		('seed_hws_1',$1,$2,'8921200000000000001','+212612000001','Maroc Telecom','in_stock',NULL,NULL,'Spare SIM Casa',$5,$5),
		('seed_hws_2',$1,$2,'8921200000000000002','+212612000002','Orange MA','reserved',$6,NULL,'Held for reserved FMC130',$5,$5),
		('seed_hws_3',$1,$3,'8921200000000000003','+212612000003','Inwi','in_stock',NULL,NULL,'Port Med spare',$5,$5),
		('seed_hws_4',$1,$2,'8921200000000000004','+212612000004','Maroc Telecom','assigned','seed_hwi_4',$4,'Paired with installed FMC130',$5,$5)
	`, tenant, siteCasa, siteTangier, dev1, now, "seed_hwi_2"); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE hardware_stock_items SET sim_id='seed_hws_4' WHERE id='seed_hwi_4'
	`); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE hardware_stock_items SET sim_id='seed_hws_2' WHERE id='seed_hwi_2'
	`); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO device_warranties (id, tenant_id, device_id, starts_at, ends_at, provider, terms, status, created_at, updated_at) VALUES
		('seed_war_1',$1,$2,$3,$4,'Ostoul Care','24-month hardware',$5,$3,$3),
		('seed_war_2',$1,$6,$3,$7,'Ostoul Care','24-month hardware',$5,$3,$3),
		('seed_war_3',$1,$8,$9,$10,'Ostoul Care','12-month hardware','expired',$3,$3)
	`, tenant, dev1, now.Add(-180*24*time.Hour), now.Add(185*24*time.Hour), "active",
		dev7, now.Add(30*24*time.Hour),
		dev5, now.Add(-400*24*time.Hour), now.Add(-35*24*time.Hour)); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rma_cases (id, tenant_id, warranty_id, device_id, status, reason, cost_cents, currency, notes, opened_by, created_at, updated_at) VALUES
		('seed_rma_1',$1,'seed_war_2',$2,'open','Intermittent GPS after harsh power cycle',0,'MAD',
		 'Critical vehicle seed_veh_7 — bench test requested','user_ops',$3,$3)
	`, tenant, dev7, now.Add(-6*time.Hour)); err != nil {
		return err
	}

	slaSoon := now.Add(6 * time.Hour)
	slaPast := now.Add(-2 * time.Hour)
	if err := mustExec(`
		INSERT INTO support_tickets (id, tenant_id, subject, description, severity, status, assignee_user_id,
			vehicle_id, device_id, sla_due_at, created_by, created_at, updated_at) VALUES
		('seed_tkt_1',$1,'GPS dropouts on Partner','Driver reports intermittent fixes on coastal Casa routes',
		 'high','in_progress','user_ops',$2,$3,$4,'user_dispatcher',$5,$5),
		('seed_tkt_2',$1,'SIM activation delay','Orange SIM reserved for Ford Transit still pending carrier',
		 'medium','open','user_ops',NULL,NULL,$6,'user_ops',$5,$5),
		('seed_tkt_3',$1,'Offline Scania at Marrakech','No messages since yesterday — check power at Marrakech Depot',
		 'critical','waiting','user_dispatcher',$7,$8,$9,'user_ops',$5,$5)
	`, tenant, "seed_veh_7", dev7, slaSoon, now, now.Add(24*time.Hour),
		"seed_veh_5", dev5, slaPast); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO support_ticket_notes (id, tenant_id, ticket_id, author_user_id, body, internal, created_at) VALUES
		('seed_tkn_1',$1,'seed_tkt_1','user_ops','Opened RMA seed_rma_1; waiting for bench confirmation.',true,$2),
		('seed_tkn_2',$1,'seed_tkt_3','user_dispatcher','Asked Marrakech Depot to verify battery voltage.',true,$2)
	`, tenant, now.Add(-1*time.Hour)); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO rental_customers (id, tenant_id, name, email, phone, national_id, license_no, docs_notes, blacklisted, notes, created_at, updated_at) VALUES
		('seed_rcu_1',$1,'Sara El Amrani','sara.elamrani@example.ma','+212661000111','BE123456','L-998877','Passport copy on file',false,'Corporate account',$2,$2),
		('seed_rcu_2',$1,'Youssef Benali','y.benali@example.ma','+212661000222','CD654321','L-112233','',true,'Do not rent — unpaid prior agreement',$2,$2),
		('seed_rcu_3',$1,'Atlas Logistics SARL','fleet@atlas-logistics.ma','+212522000333','ICE-998877','L-445566','Trade register + insurance cert',false,'B2B monthly account',$2,$2)
	`, tenant, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_rate_plans (id, tenant_id, name, currency, daily_cents, hourly_cents, per_km_cents, overtime_cents, excess_km_cents, included_km_per_day, active, notes, created_at, updated_at) VALUES
		('seed_rrp_1',$1,'Standard daily','MAD',45000,5000,120,8000,150,200,true,'Includes 200 km/day',$2,$2),
		('seed_rrp_2',$1,'Weekend promo','MAD',35000,4000,100,7000,120,150,true,'Fri–Mon special',$2,$2)
	`, tenant, now); err != nil {
		return err
	}

	rentStart := now.Add(24 * time.Hour)
	rentEnd := now.Add(72 * time.Hour)
	activeStart := now.Add(-48 * time.Hour)
	activeEnd := now.Add(24 * time.Hour)
	returnedStart := now.Add(-10 * 24 * time.Hour)
	returnedEnd := now.Add(-3 * 24 * time.Hour)
	overdueStart := now.Add(-5 * 24 * time.Hour)
	overdueEnd := now.Add(-2 * 24 * time.Hour)
	stolenStart := now.Add(-3 * 24 * time.Hour)
	stolenEnd := now.Add(4 * 24 * time.Hour)

	// R1 registry: draft + reserved (vehicle block linked).
	if err := mustExec(`
		INSERT INTO rental_agreements (
			id, tenant_id, customer_id, vehicle_id, rate_plan_id, branch_id, status,
			start_at, end_at, deposit_cents, currency, notes, created_at, updated_at
		) VALUES
		('seed_rag_1',$1,'seed_rcu_1',$2,'seed_rrp_1',$3,'reserved',$4,$5,200000,'MAD','Demo reserved weekend hire',$6,$6),
		('seed_rag_2',$1,'seed_rcu_1','','seed_rrp_2',$3,'draft',NULL,NULL,0,'MAD','Draft awaiting vehicle',$6,$6)
	`, tenant, "seed_veh_2", brCasa, rentStart, rentEnd, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_vehicle_blocks (id, tenant_id, vehicle_id, agreement_id, kind, start_at, end_at, notes, created_at) VALUES
		('seed_rvb_1',$1,'seed_veh_2','seed_rag_1','reserved',$2,$3,'Seed reserved block',$4)
	`, tenant, rentStart, rentEnd, now); err != nil {
		return err
	}

	// R2–R4 active hire: checkout + damage + geofence limit + mileage breach + draft charges.
	if err := mustExec(`
		INSERT INTO rental_agreements (
			id, tenant_id, customer_id, vehicle_id, rate_plan_id, branch_id, status,
			start_at, end_at, deposit_cents, currency, odo_baseline_km, fuel_baseline,
			mileage_limit_km, overdue_grace_minutes, notes, created_at, updated_at
		) VALUES
		('seed_rag_3',$1,'seed_rcu_1',$2,'seed_rrp_1',$3,'active',$4,$5,150000,'MAD',42100,'3/4',
		 450,60,'Active hire with checkout, limits, and draft charges',$6,$6)
	`, tenant, "seed_veh_6", brCasa, activeStart, activeEnd, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_vehicle_blocks (id, tenant_id, vehicle_id, agreement_id, kind, start_at, end_at, notes, created_at) VALUES
		('seed_rvb_3',$1,'seed_veh_6','seed_rag_3','out',$2,$3,'Active out block',$4)
	`, tenant, activeStart, activeEnd, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_agreement_geofences (agreement_id, tenant_id, geofence_id) VALUES
		('seed_rag_3',$1,'seed_gf_1'),
		('seed_rag_3',$1,'seed_gf_3')
	`, tenant); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_checkouts (id, tenant_id, agreement_id, checked_out_at, odo_km, fuel_level, photo_keys, signature_key, checklist, notes, created_by, created_at) VALUES
		('seed_rco_3',$1,'seed_rag_3',$2,42100,'3/4','["rental/seed/checkout_front.jpg"]'::jsonb,'rental/seed/sig_checkout.png',
		 '{"tires":"ok","lights":"ok"}'::jsonb,'Handover at Casa branch','user_ops',$3)
	`, tenant, activeStart, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_damage_reports (id, tenant_id, agreement_id, checklist, photo_keys, cost_lines, total_cents, currency, notes, reported_at, created_by, created_at) VALUES
		('seed_rdm_3',$1,'seed_rag_3','{"bumper":"scuff"}'::jsonb,'["rental/seed/damage_bumper.jpg"]'::jsonb,
		 '[{"label":"Front bumper polish","amountCents":35000}]'::jsonb,35000,'MAD','Minor scuff noted at pickup',$2,'user_ops',$2)
	`, tenant, activeStart.Add(time.Hour)); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO alerts (id, tenant_id, severity, type, vehicle_id, status, assigned_to, created_at) VALUES
		('seed_al_rental_mileage',$1,'warning','rental_mileage_exceeded','seed_veh_6','active','dispatcher@atlas-transport.ma',$2),
		('seed_al_rental_geo',$1,'warning','rental_geofence_limit','seed_veh_6','active','dispatcher@atlas-transport.ma',$2)
	`, tenant, now.Add(-6*time.Hour)); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_limit_breaches (
			id, tenant_id, agreement_id, kind, geofence_id, distance_km, limit_km, detail, alert_id, dedupe_key, occurred_at, created_at
		) VALUES
		('seed_rlb_mileage',$1,'seed_rag_3','mileage','',520,450,
		 '{"distanceKm":520,"limitKm":450}'::jsonb,'seed_al_rental_mileage','rental.mileage:seed_rag_3',$2,$2),
		('seed_rlb_geo',$1,'seed_rag_3','geofence','seed_gf_1',NULL,NULL,
		 '{"geofenceId":"seed_gf_1","event":"exited"}'::jsonb,'seed_al_rental_geo','rental.geofence:seed_rag_3:seed_gf_1',$3,$3)
	`, tenant, now.Add(-6*time.Hour), now.Add(-5*time.Hour)); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_usage_charges (
			id, tenant_id, agreement_id, kind, label, quantity, unit_cents, amount_cents, currency, meta, created_at
		) VALUES
		('seed_ruc_3_base',$1,'seed_rag_3','base','Base daily (2d)',2,45000,90000,'MAD','{"days":2}'::jsonb,$2),
		('seed_ruc_3_excess',$1,'seed_rag_3','excess_km','Excess km (70)',70,150,10500,'MAD','{"usedKm":520,"includedKm":400}'::jsonb,$2),
		('seed_ruc_3_damage',$1,'seed_rag_3','damage','Front bumper polish',1,35000,35000,'MAD','{"damageReportId":"seed_rdm_3"}'::jsonb,$2)
	`, tenant, now); err != nil {
		return err
	}

	// R4 returned agreement: full checkout → return → charges (utilization row).
	if err := mustExec(`
		INSERT INTO rental_agreements (
			id, tenant_id, customer_id, vehicle_id, rate_plan_id, branch_id, status,
			start_at, end_at, deposit_cents, currency, odo_baseline_km, fuel_baseline,
			mileage_limit_km, overdue_grace_minutes, notes, created_at, updated_at
		) VALUES
		('seed_rag_4',$1,'seed_rcu_3','seed_veh_8','seed_rrp_1',$2,'returned',$3,$4,250000,'MAD',88100,'full',
		 1400,60,'Returned B2B hire — utilization sample',$5,$5)
	`, tenant, brCasa, returnedStart, returnedEnd, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_checkouts (id, tenant_id, agreement_id, checked_out_at, odo_km, fuel_level, photo_keys, signature_key, checklist, notes, created_by, created_at) VALUES
		('seed_rco_4',$1,'seed_rag_4',$2,88100,'full','["rental/seed/checkout_rag4.jpg"]'::jsonb,'rental/seed/sig_rag4_out.png',
		 '{"body":"clean"}'::jsonb,'Departed Agadir corridor','user_dispatcher',$3)
	`, tenant, returnedStart, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_returns (id, tenant_id, agreement_id, returned_at, odo_km, fuel_level, photo_keys, signature_key, checklist, notes, created_by, created_at) VALUES
		('seed_rrt_4',$1,'seed_rag_4',$2,89240,'3/4','["rental/seed/return_rag4.jpg"]'::jsonb,'rental/seed/sig_rag4_in.png',
		 '{"body":"ok"}'::jsonb,'Returned to Casa DC','user_ops',$3)
	`, tenant, returnedEnd, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_usage_charges (
			id, tenant_id, agreement_id, kind, label, quantity, unit_cents, amount_cents, currency, meta, created_at
		) VALUES
		('seed_ruc_4_base',$1,'seed_rag_4','base','Base daily (7d)',7,45000,315000,'MAD','{"days":7}'::jsonb,$2),
		('seed_ruc_4_excess',$1,'seed_rag_4','excess_km','Excess km (0)',0,150,0,'MAD','{"usedKm":1140,"includedKm":1400}'::jsonb,$2)
	`, tenant, returnedEnd); err != nil {
		return err
	}

	// R3 overdue board: active past end_at + grace.
	if err := mustExec(`
		INSERT INTO rental_agreements (
			id, tenant_id, customer_id, vehicle_id, rate_plan_id, branch_id, status,
			start_at, end_at, deposit_cents, currency, odo_baseline_km, fuel_baseline,
			mileage_limit_km, overdue_grace_minutes, notes, created_at, updated_at
		) VALUES
		('seed_rag_5',$1,'seed_rcu_3','seed_veh_4','seed_rrp_2',$2,'active',$3,$4,100000,'MAD',31200,'1/2',
		 600,60,'Overdue — grace elapsed (Overdue board)',$5,$5)
	`, tenant, brCasa, overdueStart, overdueEnd, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_vehicle_blocks (id, tenant_id, vehicle_id, agreement_id, kind, start_at, end_at, notes, created_at) VALUES
		('seed_rvb_5',$1,'seed_veh_4','seed_rag_5','out',$2,$3,'Overdue out block',$4)
	`, tenant, overdueStart, overdueEnd.Add(7*24*time.Hour), now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_checkouts (id, tenant_id, agreement_id, checked_out_at, odo_km, fuel_level, photo_keys, signature_key, checklist, notes, created_by, created_at) VALUES
		('seed_rco_5',$1,'seed_rag_5',$2,31200,'1/2','[]'::jsonb,'',
		 '{}'::jsonb,'Short-term promo hire','user_ops',$3)
	`, tenant, overdueStart, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO alerts (id, tenant_id, severity, type, vehicle_id, status, assigned_to, created_at) VALUES
		('seed_al_rental_overdue',$1,'warning','rental_overdue','seed_veh_4','active','dispatcher@atlas-transport.ma',$2)
	`, tenant, overdueEnd.Add(90*time.Minute)); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_limit_breaches (
			id, tenant_id, agreement_id, kind, geofence_id, distance_km, limit_km, detail, alert_id, dedupe_key, occurred_at, created_at
		) VALUES
		('seed_rlb_overdue',$1,'seed_rag_5','overdue','',NULL,NULL,
		 '{"endAt":true,"graceMinutes":60}'::jsonb,'seed_al_rental_overdue','rental.overdue:seed_rag_5',$2,$2)
	`, tenant, overdueEnd.Add(90*time.Minute)); err != nil {
		return err
	}

	// R5 stolen + linked immobilize (vehicle held stationary for safety gate demos).
	if err := mustExec(`
		INSERT INTO rental_agreements (
			id, tenant_id, customer_id, vehicle_id, rate_plan_id, branch_id, status,
			start_at, end_at, deposit_cents, currency, odo_baseline_km, fuel_baseline,
			mileage_limit_km, overdue_grace_minutes, notes, created_at, updated_at
		) VALUES
		('seed_rag_6',$1,'seed_rcu_1','seed_veh_7','seed_rrp_1',$2,'stolen',$3,$4,300000,'MAD',19850,'full',
		 800,60,'Stolen case demo — immobilize linked',$5,$5)
	`, tenant, brCasa, stolenStart, stolenEnd, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_vehicle_blocks (id, tenant_id, vehicle_id, agreement_id, kind, start_at, end_at, notes, created_at) VALUES
		('seed_rvb_6',$1,'seed_veh_7','seed_rag_6','out',$2,$3,'Stolen — still blocked out',$4)
	`, tenant, stolenStart, stolenEnd, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_checkouts (id, tenant_id, agreement_id, checked_out_at, odo_km, fuel_level, photo_keys, signature_key, checklist, notes, created_by, created_at) VALUES
		('seed_rco_6',$1,'seed_rag_6',$2,19850,'full','[]'::jsonb,'',
		 '{}'::jsonb,'Checked out before theft report','user_dispatcher',$3)
	`, tenant, stolenStart, now); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE vehicle_current_state SET speed_kmh=0, ignition=false WHERE tenant_id=$1 AND vehicle_id='seed_veh_7'
	`, tenant); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO immobilize_tenant_policy (tenant_id, two_person_required, school_allowed, updated_at)
		VALUES ($1,false,false,$2)
		ON CONFLICT (tenant_id) DO UPDATE SET two_person_required=false, school_allowed=false, updated_at=EXCLUDED.updated_at
	`, tenant, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO immobilize_requests (
			id, tenant_id, vehicle_id, agreement_id, reason, status,
			requester_user_id, approver_user_id, speed_kmh_at_request, speed_kmh_at_approve,
			command_id, command_stubbed, created_at, updated_at, approved_at, acked_at
		) VALUES
		('seed_imr_stolen',$1,'seed_veh_7','seed_rag_6','Stolen case seed_rsc_1 — engine stop after recover report',
		 'acked','user_dispatcher','user_admin',0,0,'traccar-cmd-seed-7703',false,$2,$2,$3,$4),
		('seed_imr_pending',$1,'seed_veh_6','seed_rag_3','Optional immobilize on active hire (approve when stationary)',
		 'pending_approval','user_ops','',0,NULL,'',false,$2,$2,NULL,NULL)
	`, tenant, now.Add(-20*time.Hour), now.Add(-19*time.Hour), now.Add(-18*time.Hour)); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO alerts (id, tenant_id, severity, type, vehicle_id, status, assigned_to, created_at) VALUES
		('seed_al_rental_stolen',$1,'critical','rental_stolen','seed_veh_7','active','admin@atlas-transport.ma',$2)
	`, tenant, now.Add(-20*time.Hour)); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO rental_stolen_cases (
			id, tenant_id, agreement_id, vehicle_id, customer_id, status, notes, police_ref,
			immobilize_request_id, alert_id, declared_by, declared_at, created_at, updated_at
		) VALUES
		('seed_rsc_1',$1,'seed_rag_6','seed_veh_7','seed_rcu_1','open',
		 'Customer reported vehicle missing from Casa hotel parking. Tracker last seen near DC.',
		 'PV-2026-88421','seed_imr_stolen','seed_al_rental_stolen','user_dispatcher',$2,$2,$2)
	`, tenant, now.Add(-20*time.Hour)); err != nil {
		return err
	}

	// O12 school vertical (S1–S5): coherent Casa morning/afternoon demo for org_atlas.
	// Linked: students↔guardians↔stops↔routes↔assignments↔runs↔attendance↔calendar↔safety↔push.
	casaLat, casaLng := 33.5731, -7.5898
	califLat, califLng := 33.5550, -7.6400
	anfaLat, anfaLng := 33.5880, -7.6320
	schoolLat, schoolLng := 33.5690, -7.6010

	if err := mustExec(`
		INSERT INTO school_students (
			id, tenant_id, first_name, last_name, external_ref, grade, class_name, status,
			medical_notes, notes, created_at, updated_at
		) VALUES
		('seed_sst_1',$1,'Amina','Alaoui','STU-1001','5','5-A','active','Peanut allergy — EpiPen in bag','Depot pickup',$2,$2),
		('seed_sst_2',$1,'Youssef','Benali','STU-1002','5','5-A','active','','Californie pickup',$2,$2),
		('seed_sst_3',$1,'Sara','El Amrani','STU-1003','6','6-B','active','','Californie pickup',$2,$2),
		('seed_sst_4',$1,'Hassan','Idrissi','STU-1004','6','6-B','active','Asthma inhaler in backpack','Anfa pickup',$2,$2),
		('seed_sst_5',$1,'Nour','Kadiri','STU-1005','5','5-A','inactive','','Left school — keep for inactive filter',$2,$2)
	`, tenant, now); err != nil {
		return err
	}
	invitedAt := now.Add(-3 * 24 * time.Hour)
	if err := mustExec(`
		INSERT INTO school_guardians (
			id, tenant_id, name, email, phone, notify_email, notify_sms, notify_push,
			notify_boarded, notify_arrival, notify_missed, quiet_hours_start, quiet_hours_end,
			notes, last_invited_at, created_at, updated_at
		) VALUES
		('seed_sgu_1',$1,'Fatima Alaoui','fatima.alaoui@example.ma','+212661100001',true,false,true,
		 true,true,true,'21:00','07:00','Mother of Amina (primary, invited)',$2,$3,$3),
		('seed_sgu_2',$1,'Karim Benali','karim.benali@example.ma','+212661100002',true,true,true,
		 true,true,true,'','','Father of Youssef — not yet invited',NULL,$3,$3),
		('seed_sgu_3',$1,'Leila El Amrani','leila.elamrani@example.ma','+212661100003',true,false,true,
		 true,false,true,'','','Mother of Sara — arrival notify off',NULL,$3,$3),
		('seed_sgu_4',$1,'Omar Alaoui','omar.alaoui@example.ma','+212661100004',true,false,true,
		 true,true,true,'','','Father of Amina (secondary contact)',NULL,$3,$3),
		('seed_sgu_5',$1,'Samira Kadiri','samira.kadiri@example.ma','+212661100005',false,true,false,
		 false,false,false,'','','Mother of inactive student Nour',NULL,$3,$3),
		('seed_sgu_6',$1,'Nadia Idrissi','nadia.idrissi@example.ma','+212661100006',true,false,true,
		 true,true,true,'','','Mother of Hassan',NULL,$3,$3)
	`, tenant, invitedAt, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO school_guardian_links (id, tenant_id, student_id, guardian_id, relationship, primary_contact, created_at) VALUES
		('seed_sgl_1',$1,'seed_sst_1','seed_sgu_1','mother',true,$2),
		('seed_sgl_2',$1,'seed_sst_2','seed_sgu_2','father',true,$2),
		('seed_sgl_3',$1,'seed_sst_3','seed_sgu_3','mother',true,$2),
		('seed_sgl_4',$1,'seed_sst_1','seed_sgu_4','father',false,$2),
		('seed_sgl_5',$1,'seed_sst_4','seed_sgu_6','mother',true,$2),
		('seed_sgl_6',$1,'seed_sst_5','seed_sgu_5','mother',true,$2),
		('seed_sgl_7',$1,'seed_sst_2','seed_sgu_1','aunt',false,$2)
	`, tenant, now); err != nil {
		return err
	}
	// Fatima also linked to Youssef as aunt — multi-child Parent app switcher for seed_sgu_1.

	if err := mustExec(`
		INSERT INTO school_routes (id, tenant_id, name, code, direction, active, notes, created_at, updated_at) VALUES
		('seed_srt_1',$1,'Casa Morning A','CMA','outbound',true,'Primary morning pickup corridor',$2,$2),
		('seed_srt_2',$1,'Casa Morning Alt','CMA-ALT','outbound',true,'Rain-day / roadworks alternate (fewer stops)',$2,$2),
		('seed_srt_3',$1,'Casa Afternoon A','CAA','inbound',true,'Afternoon return — School → Depot',$2,$2)
	`, tenant, now); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO school_stops (
			id, tenant_id, route_id, seq, name, site_id, lat, lng, window_start, window_end,
			geofence_id, radius_m, notes, created_at, updated_at
		) VALUES
		-- Morning A
		('seed_ssp_1',$1,'seed_srt_1',0,'Depot Casa',$6,$2,$3,'07:15','07:25','',80,'First pickup hub',$7,$7),
		('seed_ssp_2',$1,'seed_srt_1',1,'Californie Stop','',$4,$5,'07:35','07:45',$8,60,'Residential cluster',$7,$7),
		('seed_ssp_3',$1,'seed_srt_1',2,'Anfa Corner','',$9,$10,'07:45','07:55','',50,'Anfa pickup',$7,$7),
		('seed_ssp_4',$1,'seed_srt_1',3,'School Gate','',$11,$12,'07:55','08:05','',50,'Drop-off',$7,$7),
		-- Morning Alt (direct)
		('seed_ssp_5',$1,'seed_srt_2',0,'Depot Casa',$6,$2,$3,'07:20','07:30','',80,'Alt first stop',$7,$7),
		('seed_ssp_6',$1,'seed_srt_2',1,'School Gate','',$11,$12,'07:50','08:05','',50,'Alt drop-off',$7,$7),
		-- Afternoon return
		('seed_ssp_7',$1,'seed_srt_3',0,'School Gate','',$11,$12,'15:45','15:55','',50,'Afternoon pickup at school',$7,$7),
		('seed_ssp_8',$1,'seed_srt_3',1,'Californie Stop','',$4,$5,'16:05','16:15',$8,60,'Home drop',$7,$7),
		('seed_ssp_9',$1,'seed_srt_3',2,'Depot Casa',$6,$2,$3,'16:25','16:35','',80,'Return to depot',$7,$7)
	`, tenant, casaLat, casaLng, califLat, califLng, siteCasa, now, "seed_gf_1", anfaLat, anfaLng, schoolLat, schoolLng); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO school_stop_passengers (stop_id, tenant_id, student_id) VALUES
		('seed_ssp_1',$1,'seed_sst_1'),
		('seed_ssp_2',$1,'seed_sst_2'),
		('seed_ssp_2',$1,'seed_sst_3'),
		('seed_ssp_3',$1,'seed_sst_4'),
		('seed_ssp_5',$1,'seed_sst_1'),
		('seed_ssp_5',$1,'seed_sst_2'),
		('seed_ssp_5',$1,'seed_sst_3'),
		('seed_ssp_5',$1,'seed_sst_4'),
		('seed_ssp_7',$1,'seed_sst_1'),
		('seed_ssp_7',$1,'seed_sst_2'),
		('seed_ssp_7',$1,'seed_sst_3'),
		('seed_ssp_7',$1,'seed_sst_4'),
		('seed_ssp_8',$1,'seed_sst_2'),
		('seed_ssp_8',$1,'seed_sst_3'),
		('seed_ssp_9',$1,'seed_sst_1'),
		('seed_ssp_9',$1,'seed_sst_4')
	`, tenant); err != nil {
		return err
	}

	effFrom := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	effTo := effFrom.AddDate(0, 6, 0)
	if err := mustExec(`
		INSERT INTO school_route_assignments (
			id, tenant_id, route_id, vehicle_id, driver_id, status, effective_from, effective_to, notes, created_at, updated_at
		) VALUES
		('seed_sra_1',$1,'seed_srt_1',$2,$3,'active',$5,$6,'Morning A — Youssef / bus 1 (phone override)',$7,$7),
		('seed_sra_2',$1,'seed_srt_3',$4,$8,'active',$5,$6,'Afternoon A — Salma / bus 2',$7,$7)
	`, tenant, veh1, drvYoussef, veh2, effFrom, effTo, now, drvSalma); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO school_tenant_settings (
			tenant_id, position_source, precision_m, share_medical_with_driver, auto_board,
			corridor_radius_m, arrival_imminent_m, notify_parent_on_deviation, updated_at
		) VALUES ($1,'hybrid',50,false,false,200,500,true,$2)
		ON CONFLICT (tenant_id) DO UPDATE SET
			position_source = EXCLUDED.position_source,
			precision_m = EXCLUDED.precision_m,
			share_medical_with_driver = EXCLUDED.share_medical_with_driver,
			auto_board = EXCLUDED.auto_board,
			corridor_radius_m = EXCLUDED.corridor_radius_m,
			arrival_imminent_m = EXCLUDED.arrival_imminent_m,
			notify_parent_on_deviation = EXCLUDED.notify_parent_on_deviation,
			updated_at = EXCLUDED.updated_at
	`, tenant, now); err != nil {
		return err
	}

	// S5 calendar: holiday (all routes), route-scoped holiday, alt-route day.
	holidayXmas := time.Date(now.Year(), 12, 25, 0, 0, 0, 0, time.UTC)
	holidayPast := runDayAdd(now, -10)
	altDay := runDayAdd(now, 3)
	if err := mustExec(`
		INSERT INTO school_calendar_exceptions (
			id, tenant_id, exception_date, kind, route_id, alt_route_id, name, notes, created_at, updated_at
		) VALUES
		('seed_sce_1',$1,$2::date,'no_service','','','Christmas break','Tenant-wide — materialize skips all routes',$5,$5),
		('seed_sce_2',$1,$3::date,'no_service','seed_srt_1','','Morning A closed (roadworks)','Route-scoped no_service demo',$5,$5),
		('seed_sce_3',$1,$4::date,'alt_route','seed_srt_1','seed_srt_2','Rain-day alternate','Materialize Morning A as Morning Alt',$5,$5)
	`, tenant, holidayXmas, holidayPast, altDay, now); err != nil {
		return err
	}
	// Per-vehicle override: morning bus prefers phone GPS; afternoon bus uses tenant hybrid default.
	if err := mustExec(`
		UPDATE vehicles SET school_position_source='phone' WHERE id=$2 AND tenant_id=$1
	`, tenant, veh1); err != nil {
		return err
	}
	if err := mustExec(`
		UPDATE vehicles SET school_position_source='' WHERE id=$2 AND tenant_id=$1
	`, tenant, veh2); err != nil {
		return err
	}

	// S3b: virtual phone-GPS device for morning bus.
	if err := mustExec(`
		INSERT INTO devices (id, tenant_id, imei, serial, model, kind, vehicle_id, state, firmware, last_message_at)
		VALUES ('seed_dev_mobile_1',$1,'MOBILE-seed_veh_1','MOBILE-seed_veh_1','mobile_driver','mobile_driver',$2,'offline','',$3)
	`, tenant, veh1, now); err != nil {
		return err
	}

	yesterday := runDayAdd(now, -1)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	yStart := yesterday.Add(7*time.Hour + 18*time.Minute)
	yDone := yesterday.Add(8*time.Hour + 8*time.Minute)
	tStart := today.Add(7*time.Hour + 16*time.Minute)

	if err := mustExec(`
		INSERT INTO alerts (id, tenant_id, severity, type, vehicle_id, status, assigned_to, notes, lat, lng, created_at) VALUES
		('seed_al_school_sos',$1,'critical','school_sos',$2,'active','dispatcher@atlas-transport.ma',
		 'Driver SOS on Morning A — near Californie',$3,$4,$5),
		('seed_al_school_missed',$1,'warning','school_missed_pickup',$2,'active','dispatcher@atlas-transport.ma',
		 'Youssef Benali not boarded at Californie',$3,$4,$6),
		('seed_al_school_dev',$1,'warning','school_route_deviation',$2,'acknowledged','ops@atlas-transport.ma',
		 'Bus outside corridor near Anfa',$7,$8,$9)
	`, tenant, veh1, califLat, califLng, tStart.Add(25*time.Minute), tStart.Add(22*time.Minute),
		anfaLat, anfaLng, tStart.Add(30*time.Minute)); err != nil {
		return err
	}

	// Yesterday: completed morning run (attendance + on-time reports).
	if err := mustExec(`
		INSERT INTO school_runs (
			id, tenant_id, assignment_id, route_id, vehicle_id, driver_id, run_date, status,
			started_at, completed_at, notes, sos_alert_id, created_at, updated_at
		) VALUES
		('seed_srn_y1',$1,'seed_sra_1','seed_srt_1',$2,$3,$4::date,'completed',$5,$6,
		 'Yesterday completed morning — report fixture','',$7,$7)
	`, tenant, veh1, drvYoussef, yesterday, yStart, yDone, now); err != nil {
		return err
	}
	yArr1, yDep1 := yStart.Add(2*time.Minute), yStart.Add(8*time.Minute)
	yArr2, yDep2 := yStart.Add(20*time.Minute), yStart.Add(28*time.Minute)
	yArr3, yDep3 := yStart.Add(32*time.Minute), yStart.Add(38*time.Minute)
	yArr4 := yStart.Add(42 * time.Minute)
	if err := mustExec(`
		INSERT INTO school_run_stops (run_id, stop_id, tenant_id, seq, status, arrived_at, departed_at) VALUES
		('seed_srn_y1','seed_ssp_1',$1,0,'departed',$2,$3),
		('seed_srn_y1','seed_ssp_2',$1,1,'departed',$4,$5),
		('seed_srn_y1','seed_ssp_3',$1,2,'departed',$6,$7),
		('seed_srn_y1','seed_ssp_4',$1,3,'arrived',$8,NULL)
	`, tenant, yArr1, yDep1, yArr2, yDep2, yArr3, yDep3, yArr4); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO school_attendance (
			id, tenant_id, run_id, student_id, stop_id, action, source, note, recorded_at, idempotency_key, created_at
		) VALUES
		('seed_sat_y1',$1,'seed_srn_y1','seed_sst_1','seed_ssp_1','board','driver_app','',$2,'seed-att-y1',$8),
		('seed_sat_y2',$1,'seed_srn_y1','seed_sst_2','seed_ssp_2','board','driver_app','',$3,'seed-att-y2',$8),
		('seed_sat_y3',$1,'seed_srn_y1','seed_sst_3','seed_ssp_2','absent','driver_app','Sick day',$4,'seed-att-y3',$8),
		('seed_sat_y4',$1,'seed_srn_y1','seed_sst_4','seed_ssp_3','board','driver_app','',$5,'seed-att-y4',$8),
		('seed_sat_y5',$1,'seed_srn_y1','seed_sst_1','seed_ssp_4','alight','driver_app','',$6,'seed-att-y5',$8),
		('seed_sat_y6',$1,'seed_srn_y1','seed_sst_2','seed_ssp_4','alight','driver_app','',$7,'seed-att-y6',$8),
		('seed_sat_y7',$1,'seed_srn_y1','seed_sst_4','seed_ssp_4','alight','driver_app','',$7,'seed-att-y7',$8)
	`, tenant, yDep1.Add(-1*time.Minute), yDep2.Add(-3*time.Minute), yDep2.Add(-1*time.Minute),
		yDep3.Add(-2*time.Minute), yArr4.Add(2*time.Minute), yArr4.Add(3*time.Minute), now); err != nil {
		return err
	}

	// Today: in-progress morning (driver@atlas / board APIs / safety) + scheduled afternoon.
	if err := mustExec(`
		INSERT INTO school_runs (
			id, tenant_id, assignment_id, route_id, vehicle_id, driver_id, run_date, status,
			started_at, completed_at, notes, sos_alert_id, created_at, updated_at
		) VALUES
		('seed_srn_1',$1,'seed_sra_1','seed_srt_1',$2,$3,$4::date,'in_progress',$5,NULL,
		 'Today Morning A — live board / SOS demo','seed_al_school_sos',$6,$6),
		('seed_srn_2',$1,'seed_sra_2','seed_srt_3',$7,$8,$4::date,'scheduled',NULL,NULL,
		 'Today Afternoon A — scheduled return','',$6,$6)
	`, tenant, veh1, drvYoussef, today, tStart, now, veh2, drvSalma); err != nil {
		return err
	}
	tArr1, tDep1 := tStart.Add(3*time.Minute), tStart.Add(9*time.Minute)
	tArr2 := tStart.Add(22 * time.Minute)
	if err := mustExec(`
		INSERT INTO school_run_stops (run_id, stop_id, tenant_id, seq, status, arrived_at, departed_at) VALUES
		('seed_srn_1','seed_ssp_1',$1,0,'departed',$2,$3),
		('seed_srn_1','seed_ssp_2',$1,1,'arrived',$4,NULL),
		('seed_srn_1','seed_ssp_3',$1,2,'pending',NULL,NULL),
		('seed_srn_1','seed_ssp_4',$1,3,'pending',NULL,NULL),
		('seed_srn_2','seed_ssp_7',$1,0,'pending',NULL,NULL),
		('seed_srn_2','seed_ssp_8',$1,1,'pending',NULL,NULL),
		('seed_srn_2','seed_ssp_9',$1,2,'pending',NULL,NULL)
	`, tenant, tArr1, tDep1, tArr2); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO school_attendance (
			id, tenant_id, run_id, student_id, stop_id, action, source, note, recorded_at, idempotency_key, created_at
		) VALUES
		('seed_sat_1',$1,'seed_srn_1','seed_sst_1','seed_ssp_1','board','driver_app','Parent live history',$2,'seed-att-1',$5),
		('seed_sat_2',$1,'seed_srn_1','seed_sst_2','seed_ssp_2','no_show','driver_app','Missed pickup — safety alert',$3,'seed-att-2',$5),
		('seed_sat_3',$1,'seed_srn_1','seed_sst_3','seed_ssp_2','board','driver_app','',$4,'seed-att-3',$5)
	`, tenant, tDep1.Add(-2*time.Minute), tArr2.Add(2*time.Minute), tArr2.Add(4*time.Minute), now); err != nil {
		return err
	}

	// Push tokens for Parent + Driver apps (no-op sender OK).
	if err := mustExec(`
		INSERT INTO mobile_push_tokens (
			id, tenant_id, subject_type, subject_id, platform, token, app_id, created_at, updated_at
		) VALUES
		('seed_mpt_parent_1',$1,'guardian','seed_sgu_1','ios','seed-fcm-parent-fatima','school_parent',$2,$2),
		('seed_mpt_driver_1',$1,'driver_user','user_driver','android','seed-fcm-driver-youssef','school_driver',$2,$2)
	`, tenant, now); err != nil {
		return err
	}

	// Parent-without-app share link for Amina (raw token seed-school-share-amina).
	if err := mustExec(`
		INSERT INTO school_share_links (
			id, tenant_id, student_id, guardian_id, token_hash, label, precision_m,
			expires_at, created_by, created_at, updated_at
		) VALUES
		('seed_ssl_1',$1,'seed_sst_1','seed_sgu_1', encode(sha256('seed-school-share-amina'::bytea), 'hex'),
		 'Fatima web share (demo)',200,$2,'seed',$3,$3)
	`, tenant, now.Add(7*24*time.Hour), now); err != nil {
		return err
	}

	if err := seedColdChain(mustExec, tenant, now, veh2, "seed_veh_8", brCasa, siteCasa, drvSalma); err != nil {
		return err
	}

	return nil
}

// seedColdChain installs O13 cold-chain demo config on refrigerated seed vehicles.
func seedColdChain(
	mustExec func(string, ...any) error,
	tenant string,
	now time.Time,
	vehChilled, vehFrozen, brCasa, siteCasa, drvSalma string,
) error {
	jobCC := "seed_job_cc1"
	chTemp2 := "seed_cc_ch_temp_2"
	chHum2 := "seed_cc_ch_hum_2"
	chDoor2 := "seed_cc_ch_door_2"
	chTemp8 := "seed_cc_ch_temp_8"
	chHum8 := "seed_cc_ch_hum_8"
	chDoor8 := "seed_cc_ch_door_8"

	// Dedicated chilled delivery so job strip / shipment profile has a live fixture.
	if err := mustExec(`
		INSERT INTO jobs (id, tenant_id, reference, customer_name, priority, status, vehicle_id, driver_id, asset_id,
			notes, created_by, scheduled_start, scheduled_end, created_at, updated_at, branch_id,
			required_payload_kg, required_license_class) VALUES
		($2,$1,'JOB-CC-1001','Marjane Cold Chain','High','in_progress',$3,$4,'',
			'Chilled retail run — cargo probe demo (2–8 °C)','seed',$5,$6,$7,$7,$8,2200,'C')
	`, tenant, jobCC, vehChilled, drvSalma, now.Add(-90*time.Minute), now.Add(4*time.Hour), now, brCasa); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO job_stops (id, tenant_id, job_id, seq, kind, address, site_id, lat, lng, window_start, window_end, status) VALUES
		('seed_jstop_cc1a',$1,$2,0,'pickup','Casablanca DC — cold dock',$3,$4,$5,$6,$7,'departed'),
		('seed_jstop_cc1b',$1,$2,1,'delivery','Marjane Californie cold aisle','',$8,$9,$10,$11,'pending')
	`, tenant, jobCC, siteCasa, placeCasaDC[0], placeCasaDC[1], now.Add(-90*time.Minute), now.Add(-30*time.Minute),
		placeMarjaneCalifornie[0], placeMarjaneCalifornie[1], now.Add(1*time.Hour), now.Add(3*time.Hour)); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO coldchain_channels (id, tenant_id, vehicle_id, channel_key, label, unit, enabled, created_at, updated_at) VALUES
		($2,$1,$3,'temp_c','Cargo temp','°C',true,$8,$8),
		($4,$1,$3,'humidity_pct','Cargo humidity','%',true,$8,$8),
		($5,$1,$3,'door_open','Rear door','',true,$8,$8),
		($6,$1,$7,'temp_c','Frozen cargo','°C',true,$8,$8),
		($9,$1,$7,'humidity_pct','Frozen humidity','%',true,$8,$8),
		($10,$1,$7,'door_open','Rear door','',true,$8,$8)
	`, tenant, chTemp2, vehChilled, chHum2, chDoor2, chTemp8, vehFrozen, now, chHum8, chDoor8); err != nil {
		return err
	}

	// Short duration on chilled probe so simulate can open excursions quickly in local demos.
	if err := mustExec(`
		INSERT INTO coldchain_thresholds (
			id, tenant_id, channel_id, min_value, max_value, duration_sec, severity, active, created_at, updated_at
		) VALUES
		('seed_cc_th_temp_2',$1,$2,2,8,60,'warning',true,$5,$5),
		('seed_cc_th_hum_2',$1,$3,40,80,300,'warning',true,$5,$5),
		('seed_cc_th_temp_8',$1,$4,-20,-15,120,'critical',true,$5,$5),
		('seed_cc_th_hum_8',$1,$6,20,60,300,'warning',true,$5,$5)
	`, tenant, chTemp2, chHum2, chTemp8, now, chHum8); err != nil {
		return err
	}

	excStart := now.Add(-3 * time.Hour)
	excOpen := now.Add(-2*time.Hour - 50*time.Minute)
	excEnd := now.Add(-2 * time.Hour)
	formingStart := now.Add(-45 * time.Second)
	if err := mustExec(`
		INSERT INTO alerts (id, tenant_id, severity, type, vehicle_id, status, assigned_to, notes, created_at) VALUES
		('seed_al_cc_temp',$1,'warning','temp_excursion',$2,'acknowledged','dispatcher@atlas-transport.ma',
		 'Closed cargo warm-up near Casa DC (seed)',$3),
		('seed_al_cc_door',$1,'warning','door_open_while_cooling',$2,'active','dispatcher@atlas-transport.ma',
		 'Door open during chill cycle (seed)',$4)
	`, tenant, vehChilled, excOpen, now.Add(-20*time.Minute)); err != nil {
		return err
	}
	if err := mustExec(`
		INSERT INTO coldchain_excursions (
			id, tenant_id, vehicle_id, channel_id, channel_key, status,
			min_observed, max_observed, threshold_min, threshold_max,
			started_at, opened_at, ended_at, acked_at, acked_by, alert_id, created_at, updated_at
		) VALUES
		('seed_cc_exc_closed',$1,$2,$3,'temp_c','acked',
		 8.4,11.2,2,8,$4,$5,$6,$6,'user_dispatcher','seed_al_cc_temp',$7,$7),
		('seed_cc_exc_forming',$1,$2,$3,'temp_c','forming',
		 8.6,9.1,2,8,$8,NULL,NULL,NULL,'','',$7,$7)
	`, tenant, vehChilled, chTemp2, excStart, excOpen, excEnd, now, formingStart); err != nil {
		return err
	}

	if err := mustExec(`
		INSERT INTO coldchain_shipment_profiles (
			id, tenant_id, name, description, min_temp_c, max_temp_c, min_humidity_pct, max_humidity_pct,
			duration_sec, job_id, created_at, updated_at
		) VALUES
		('seed_csp_1',$1,'Chilled retail 2–8 °C','Default Marjane / Carrefour chilled aisle',2,8,40,80,300,'',$2,$2),
		('seed_csp_2',$1,'Frozen -20–-15 °C','Ice cream / frozen protein',-20,-15,20,60,300,'',$2,$2),
		('seed_csp_job',$1,'JOB-CC-1001 chilled setpoints','Linked profile for in-progress cold job',2,8,40,80,60,$3,$2,$2)
	`, tenant, now, jobCC); err != nil {
		return err
	}

	calOK := now.Add(-40 * 24 * time.Hour)
	calDue := now.Add(5 * 24 * time.Hour)
	calOverdue := now.Add(-10 * 24 * time.Hour)
	if err := mustExec(`
		INSERT INTO coldchain_calibrations (
			id, tenant_id, vehicle_id, probe_id, channel_key, calibrated_at, due_at,
			certificate_object_key, certificate_name, notes, created_at, updated_at
		) VALUES
		('seed_cc_cal_1',$1,$2,'probe-cargo-1','temp_c',$3,$4,'','',
		 'Annual cargo probe — due soon for calibration board',$7,$7),
		('seed_cc_cal_2',$1,$2,'probe-hum-1','humidity_pct',$3,$4,'','',
		 'Humidity sensor paired with cargo probe',$7,$7),
		('seed_cc_cal_3',$1,$5,'probe-frozen-1','temp_c',$6,$8,'','',
		 'Frozen unit — overdue calibration (demo)',$7,$7)
	`, tenant, vehChilled, calOK, calDue, vehFrozen, calOverdue.Add(-365*24*time.Hour), now, calOverdue); err != nil {
		return err
	}

	return nil
}

// runDayAdd returns UTC midnight for today+days (school run_date helper).
func runDayAdd(now time.Time, days int) time.Time {
	d := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	return d.AddDate(0, 0, days)
}

func seedCount() int {
	n := 50
	if v := strings.TrimSpace(os.Getenv("OSTOUL_SEED_COUNT")); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			n = parsed
		}
	}
	if n < 8 {
		n = 8 // curated demo vehicles are always included
	}
	return n
}

// seedDriverName returns a realistic Moroccan full name for generated drivers.
// Indices 1–6 are curated in SQL; this is used from index 7 upward.
func seedDriverName(i int) string {
	first := []string{
		"Hassan", "Amina", "Mehdi", "Nadia", "Said", "Laila", "Hamza", "Imane",
		"Adil", "Sara", "Amine", "Khadija", "Bilal", "Nour", "Reda", "Hiba",
		"Anas", "Soukaina", "Younes", "Meriem", "Ismail", "Ghita", "Othmane", "Zineb",
		"Tarik", "Asmae", "Walid", "Ibtissam", "Nabil", "Sanaa", "Jalal", "Rim",
		"Samir", "Wiam", "Hicham", "Dounia", "Ayoub", "Salma", "Badr", "Ilham",
		"Fouad", "Meryem", "Khalid", "Naima", "Yassine", "Hajar", "Abdelali", "Siham",
	}
	last := []string{
		"Alaoui", "Idrissi", "Chraibi", "Kadiri", "Benjelloun", "Ouazzani", "Squalli", "Filali",
		"Berrada", "Amrani", "Lahlou", "Sennaoui", "Tahiri", "Bouziane", "Kettani", "Naciri",
		"Sebti", "Hakimi", "Ziani", "Mokhtari", "Bennouna", "Cherkaoui", "Lamrani", "Fassi",
		"Tazi", "Mansouri", "El Amrani", "Bennani", "El Fassi", "Benali", "Ouahbi", "Sefrioui",
	}
	// Offset so index 7 does not collide with curated first-six naming style.
	idx := i - 7
	if idx < 0 {
		idx = 0
	}
	return first[idx%len(first)] + " " + last[(idx/len(first))%len(last)]
}

// applyLoadStatuses keeps curated demo variety on the first 8 vehicles, then
// fills remaining slots so the fleet has ~parkedTarget parked and
// ~maintTarget maintenance; everything else stays moving for load tests.
func applyLoadStatuses(vehicles []seedVeh, parkedTarget, maintTarget int) {
	if len(vehicles) == 0 {
		return
	}
	parkedNeed, maintNeed := parkedTarget, maintTarget
	for i := range vehicles {
		switch vehicles[i].status {
		case "parked":
			parkedNeed--
		case "maintenance":
			maintNeed--
		}
	}
	// Prefer converting generated (index >= 8) moving vehicles.
	for i := len(vehicles) - 1; i >= 0 && (parkedNeed > 0 || maintNeed > 0); i-- {
		if i < 8 {
			continue // leave curated statuses alone
		}
		if vehicles[i].status != "moving" {
			continue
		}
		if parkedNeed > 0 {
			vehicles[i].status = "parked"
			vehicles[i].speed = 0
			parkedNeed--
			continue
		}
		if maintNeed > 0 {
			vehicles[i].status = "maintenance"
			vehicles[i].speed = 0
			maintNeed--
		}
	}
}

func seedPresenceMotion(status string) (presence, motion, override string) {
	switch status {
	case "moving":
		return "online", "moving", ""
	case "idling":
		return "online", "idling", ""
	case "parked":
		return "online", "parked", ""
	case "offline":
		return "offline", "parked", ""
	case "maintenance":
		return "offline", "parked", "maintenance"
	case "critical":
		return "online", "moving", "critical"
	default:
		return "offline", "parked", ""
	}
}

type coldChainSeedProfile struct {
	tempC, humidity float64
	doorOpen        bool
}

// seedColdChainProfile returns live probe values for refrigerated demo vehicles.
func seedColdChainProfile(vehicleID string) (coldChainSeedProfile, bool) {
	switch vehicleID {
	case "seed_veh_2": // Iveco Daily — chilled retail
		return coldChainSeedProfile{tempC: 4.2, humidity: 62, doorOpen: false}, true
	case "seed_veh_8": // MAN TGX — frozen corridor
		return coldChainSeedProfile{tempC: -17.5, humidity: 38, doorOpen: false}, true
	default:
		return coldChainSeedProfile{}, false
	}
}

// seedEngineHours seeds cumulative hours on heavy / CAN-capable demo trucks.
func seedEngineHours(vehicleID string, idx int) (float64, bool) {
	switch vehicleID {
	case "seed_veh_3", "seed_veh_5", "seed_veh_6", "seed_veh_8":
		return 8200 + float64(idx)*37.5, true
	default:
		return 0, false
	}
}

func nullableTime(ok bool, t time.Time) any {
	if !ok {
		return nil
	}
	return t
}

func nullableFloat(attrs map[string]any, key string) any {
	v, ok := attrs[key]
	if !ok {
		return nil
	}
	return v
}

// cityFromLatLng maps seed coordinates to demo city labels.
func cityFromLatLng(lat, lng float64) string {
	type ref struct {
		name     string
		lat, lng float64
	}
	refs := []ref{
		{"Casablanca", 33.57, -7.59},
		{"Rabat", 34.02, -6.84},
		{"Kenitra", 34.26, -6.58},
		{"Tangier", 35.76, -5.83},
		{"Tangier Med", 35.89, -5.50},
		{"Marrakech", 31.63, -7.98},
		{"Agadir", 30.43, -9.60},
	}
	best := refs[0].name
	bestD := 1e18
	for _, r := range refs {
		dlat, dlng := lat-r.lat, lng-r.lng
		d := dlat*dlat + dlng*dlng
		if d < bestD {
			bestD = d
			best = r.name
		}
	}
	return best
}

func insertTripBreadcrumbs(
	exec func(string, ...any) error,
	tenant, tripID, vehicleID, deviceID string,
	baseSpeed float64,
	from, to time.Time,
	n int,
	path [][2]float64,
	syncLivePos bool,
) error {
	if n < 2 {
		n = 2
	}
	if len(path) < 2 {
		return nil
	}
	span := to.Sub(from)
	if span <= 0 {
		span = time.Hour
	}
	var endLat, endLng float64
	var endCity string
	var endFuel float64
	for i := 0; i < n; i++ {
		frac := float64(i) / float64(n-1)
		seg := frac * float64(len(path)-1)
		si := int(seg)
		if si >= len(path)-1 {
			si = len(path) - 2
		}
		local := seg - float64(si)
		lat := path[si][0] + (path[si+1][0]-path[si][0])*local
		lng := path[si][1] + (path[si+1][1]-path[si][1])*local
		endLat, endLng = lat, lng
		at := from.Add(time.Duration(float64(span) * frac))
		speed := baseSpeed
		if speed <= 0 {
			speed = 55
		}
		city := cityFromLatLng(lat, lng)
		fuel := 70.0 - float64(i)*1.5
		endCity, endFuel = city, fuel
		attrMap := map[string]any{"city": city, "fuel": fuel, "odometer": 50000 + float64(i)*12}
		if profile, ok := seedColdChainProfile(vehicleID); ok {
			// Drift slightly along the trip so series charts are non-flat.
			t := profile.tempC + float64(i%5)*0.15
			h := profile.humidity + float64(i%3)
			attrMap["temp"] = t
			attrMap["humidity"] = h
			attrMap["door"] = i > 0 && i < 3 // brief door-open near start
		}
		if hours, ok := seedEngineHours(vehicleID, i); ok {
			attrMap["engineHours"] = hours + float64(i)*0.05
		}
		attrs, err := json.Marshal(attrMap)
		if err != nil {
			return err
		}
		ignition := true
		if err := exec(`
			INSERT INTO positions (id, tenant_id, device_id, vehicle_id, lat, lng, speed_kmh, heading, altitude_m, ignition, recorded_at, received_at, attributes)
			VALUES ($1,$2,$3,$4,$5,$6,$7,90,40,$8,$9,$9,$10::jsonb)`,
			"seed_bc_"+tripID+"_"+itoa(i), tenant, deviceID, vehicleID, lat, lng, speed, ignition, at, string(attrs)); err != nil {
			return err
		}
	}
	if syncLivePos {
		attrMap := map[string]any{"city": endCity, "fuel": endFuel, "odometer": 50000 + float64(n-1)*12}
		if profile, ok := seedColdChainProfile(vehicleID); ok {
			attrMap["temp"] = profile.tempC
			attrMap["humidity"] = profile.humidity
			attrMap["door"] = false
		}
		if hours, ok := seedEngineHours(vehicleID, n-1); ok {
			attrMap["engineHours"] = hours + float64(n-1)*0.05
		}
		attrs, err := json.Marshal(attrMap)
		if err != nil {
			return err
		}
		speed := baseSpeed
		if speed <= 0 {
			speed = 55
		}
		if err := exec(`
			UPDATE positions SET lat=$3, lng=$4, speed_kmh=$5, recorded_at=$6, received_at=$6, attributes=$7::jsonb, ignition=true
			WHERE id=$1 AND tenant_id=$2`,
			"seed_pos_"+vehicleID, tenant, endLat, endLng, speed, to, string(attrs)); err != nil {
			return err
		}
	}
	return nil
}

func pathDistanceKm(path [][2]float64) float64 {
	var sum float64
	for i := 1; i < len(path); i++ {
		sum += geo.HaversineKm(path[i-1][0], path[i-1][1], path[i][0], path[i][1])
	}
	return sum
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// syncTraccarDevices registers seed devices in Traccar via the same DeviceService
// EnsureMapping path used by POST /devices (Provision). No-op when the API token is unset.
func syncTraccarDevices(ctx context.Context, pool *pgxpool.Pool, cfg config.Config) (int, error) {
	token, err := traccar.ResolveAPIToken(ctx, cfg.Traccar.BaseURL, cfg.Traccar.APIToken, cfg.Traccar.Email, cfg.Traccar.Password, cfg.Env)
	if err != nil {
		// No credentials configured — seed still works; simulate will fail loudly later.
		if cfg.Traccar.APIToken == "" && cfg.Traccar.Email == "" && cfg.Traccar.Password == "" {
			return 0, nil
		}
		return 0, err
	}
	cfg.Traccar.APIToken = token
	mapper := &devicespg.Mapper{Pool: pool}
	httpClient := traccar.NewHTTPCommandClient(cfg.Traccar.BaseURL, cfg.Traccar.APIToken)
	svc := &devicespg.DeviceService{
		Repo:     &devicespg.DeviceRepo{Pool: pool},
		Mapper:   mapper,
		Commands: &traccar.DeviceCommands{Mapper: mapper, Client: httpClient, Devices: httpClient},
	}
	rows, err := pool.Query(ctx, `
		SELECT d.id, d.tenant_id
		FROM devices d
		WHERE d.id LIKE 'seed_%' AND COALESCE(d.kind, 'hardware') = 'hardware'
		ORDER BY d.id`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type item struct{ id, tenant string }
	var list []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.tenant); err != nil {
			return 0, err
		}
		list = append(list, it)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	workers := 8
	if v := strings.TrimSpace(os.Getenv("OSTOUL_SEED_SYNC_WORKERS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			workers = n
		}
	}
	if workers > len(list) {
		workers = len(list)
	}
	if workers < 1 {
		return 0, nil
	}

	jobs := make(chan item, len(list))
	var synced atomic.Int64
	var once sync.Once
	var firstErr error
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range jobs {
				if _, err := svc.EnsureMapping(ctx, it.tenant, it.id); err != nil {
					once.Do(func() { firstErr = fmt.Errorf("ensure %s: %w", it.id, err) })
					continue
				}
				synced.Add(1)
			}
		}()
	}
	for _, it := range list {
		jobs <- it
	}
	close(jobs)
	wg.Wait()
	return int(synced.Load()), firstErr
}
