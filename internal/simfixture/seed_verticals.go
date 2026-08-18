package simfixture

import (
	"time"

	"github.com/ostoul/ostoul-api/internal/waste"
)

type seedFn func(string, ...any) error

// seedVerticalRegistries inserts catalog data for every Ostoul vertical (no in-progress ops).
func seedVerticalRegistries(must seedFn, tenant string, now time.Time) error {
	if err := seedColdChainRegistry(must, tenant, now); err != nil {
		return err
	}
	if err := seedWasteRegistry(must, tenant, now); err != nil {
		return err
	}
	if err := seedFieldServiceRegistry(must, tenant, now); err != nil {
		return err
	}
	if err := seedSchoolRegistry(must, tenant, now); err != nil {
		return err
	}
	if err := seedConstructionRegistry(must, tenant, now); err != nil {
		return err
	}
	if err := seedRentalRegistry(must, tenant, now); err != nil {
		return err
	}
	return seedImmobilizeRegistry(must, tenant, now)
}

func seedColdChainRegistry(must seedFn, tenant string, now time.Time) error {
	if err := must(`
		INSERT INTO coldchain_channels (id, tenant_id, vehicle_id, channel_key, label, unit, enabled, created_at, updated_at) VALUES
		('seed_cc_ch_temp_2',$1,$2,'temp_c','Cargo temp','°C',true,$4,$4),
		('seed_cc_ch_hum_2',$1,$2,'humidity_pct','Cargo humidity','%',true,$4,$4),
		('seed_cc_ch_door_2',$1,$2,'door_open','Rear door','',true,$4,$4),
		('seed_cc_ch_temp_8',$1,$3,'temp_c','Frozen cargo','°C',true,$4,$4),
		('seed_cc_ch_hum_8',$1,$3,'humidity_pct','Frozen humidity','%',true,$4,$4),
		('seed_cc_ch_door_8',$1,$3,'door_open','Rear door','',true,$4,$4)`,
		tenant, VehColdChilled, VehColdFrozen, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO coldchain_thresholds (
			id, tenant_id, channel_id, min_value, max_value, duration_sec, severity, active, created_at, updated_at
		) VALUES
		('seed_cc_th_temp_2',$1,'seed_cc_ch_temp_2',2,8,60,'warning',true,$2,$2),
		('seed_cc_th_hum_2',$1,'seed_cc_ch_hum_2',40,80,300,'warning',true,$2,$2),
		('seed_cc_th_temp_8',$1,'seed_cc_ch_temp_8',-20,-15,120,'critical',true,$2,$2),
		('seed_cc_th_hum_8',$1,'seed_cc_ch_hum_8',20,60,300,'warning',true,$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO coldchain_shipment_profiles (
			id, tenant_id, name, description, min_temp_c, max_temp_c, min_humidity_pct, max_humidity_pct,
			duration_sec, job_id, created_at, updated_at
		) VALUES
		('seed_csp_chilled',$1,'Chilled pharma','Simday chilled profile',2,8,40,80,60,'',$2,$2),
		('seed_csp_frozen',$1,'Frozen seafood','Simday frozen profile',-20,-15,20,60,120,'',$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	return must(`
		INSERT INTO coldchain_calibrations (
			id, tenant_id, vehicle_id, probe_id, channel_key, calibrated_at, due_at,
			certificate_name, notes, created_at, updated_at
		) VALUES
		('seed_cc_cal_2',$1,$2,'probe-1','temp_c',$3,$4,'CAL-2026-002','Chilled probe annual',$3,$3),
		('seed_cc_cal_8',$1,$5,'probe-1','temp_c',$3,$4,'CAL-2026-008','Frozen probe annual',$3,$3)`,
		tenant, VehColdChilled, now.Add(-90*24*time.Hour), now.Add(275*24*time.Hour), VehColdFrozen)
}

func seedWasteRegistry(must seedFn, tenant string, now time.Time) error {
	mask := waste.WeekdayWeekdays | waste.WeekdaySat | waste.WeekdaySun
	if err := must(`
		INSERT INTO waste_contracts (id, tenant_id, name, municipality, code, reporting_period, sla_notes, starts_on, ends_on, active, notes, created_at, updated_at) VALUES
		('seed_wctr_1',$1,'Casa Municipal Collection','Casablanca','CAS-MUN-2026','weekly','Miss rate < 5%',$2::date,NULL,true,'Simday contract',$3,$3)`,
		tenant, now.Format("2006-01-02"), now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO waste_routes (id, tenant_id, contract_id, name, code, default_vehicle_id, default_driver_id, weekday_mask, active, notes, created_at, updated_at) VALUES
		('seed_wrt_1',$1,'seed_wctr_1','Ain Sebaa Loop','CAS-A',$2,'seed_drv_1',$3,true,'Morning municipal — dedicated waste vehicle',$4,$4),
		('seed_wrt_2',$1,'seed_wctr_1','Centre Loop','CAS-B',$5,'seed_drv_6',$3,true,'Secondary loop — intentional misses',$4,$4)`,
		tenant, VehWasteA, mask, now, VehWasteB); err != nil {
		return err
	}
	lat1, lng1 := PlaceCasaDC[0]+0.008, PlaceCasaDC[1]-0.006
	lat2, lng2 := PlaceCasaCentre[0]-0.01, PlaceCasaCentre[1]-0.01
	lat3, lng3 := PlaceAnfa[0], PlaceAnfa[1]
	return must(`
		INSERT INTO waste_stops (id, tenant_id, route_id, seq, name, geofence_id, lat, lng, radius_m, notes, created_at, updated_at) VALUES
		('seed_wst_1',$1,'seed_wrt_1',0,'Ain Sebaa bin cluster','seed_gf_stop_waste_1',$2,$3,60,'',$8,$8),
		('seed_wst_2',$1,'seed_wrt_1',1,'Maarif residential','seed_gf_stop_waste_2',$4,$5,60,'',$8,$8),
		('seed_wst_3',$1,'seed_wrt_1',2,'Anfa corner','seed_gf_stop_waste_3',$6,$7,60,'',$8,$8),
		('seed_wst_4',$1,'seed_wrt_2',0,'Centre stop A','seed_gf_stop_calif',$9,$10,80,'',$8,$8),
		('seed_wst_5',$1,'seed_wrt_2',1,'Centre stop B','seed_gf_stop_sidi',$11,$12,80,'Will miss',$8,$8)`,
		tenant, lat1, lng1, lat2, lng2, lat3, lng3, now,
		PlaceMarjaneCalifornie[0], PlaceMarjaneCalifornie[1],
		PlaceSidiMaarouf[0], PlaceSidiMaarouf[1])
}

func seedFieldServiceRegistry(must seedFn, tenant string, now time.Time) error {
	return must(`
		INSERT INTO field_service_presets (
			id, tenant_id, name, industry, customer_name, priority, notes, branch_id,
			sla_hours, default_window_minutes, stops, active, created_at, updated_at
		) VALUES
		('seed_fsp_1',$1,'Last-mile delivery','last_mile','',
		 'Medium','Simday FS preset',$2,2,120,
		 '[{"kind":"pickup","address":"Casablanca DC","lat":33.5892,"lng":-7.6328},{"kind":"delivery","address":"Californie","lat":33.5550,"lng":-7.6400}]'::jsonb,
		 true,$3,$3),
		('seed_fsp_sla',$1,'Urgent repair','field_service','',
		 'High','Tiny SLA for breach demo',$2,0,30,
		 '[{"kind":"service","address":"Rabat Hub","lat":33.9716,"lng":-6.8498}]'::jsonb,
		 true,$3,$3)`,
		tenant, "seed_br_casa", now)
}

func seedConstructionRegistry(must seedFn, tenant string, now time.Time) error {
	if err := must(`
		INSERT INTO construction_assets (
			tenant_id, vehicle_id, equipment_class, hour_meter_source, label,
			current_hours, current_source, last_sample_at, created_at, updated_at
		) VALUES
		($1,$2,'excavator','can','CAT 320 North',8420,'can',$5,$5,$5),
		($1,$3,'heavy_truck','can','Scania R450 rental yard',9100,'can',$5,$5,$5),
		($1,$4,'crane','estimated','Volvo FH crane',7650,'estimated',$5,$5,$5)`,
		tenant, VehConstruction, VehRental, VehChaosOOS, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO construction_worksites (
			id, tenant_id, geofence_id, name, project_code, contractor,
			schedule_start, schedule_end, timezone, active, notes, created_at, updated_at
		) VALUES
		('seed_cx_site_tng',$1,'seed_gf_2','Tanger Med Phase 2','TNG-P2','Atlas Heavy',
		 '07:00','18:00','Africa/Casablanca',true,'North corridor site',$2,$2),
		('seed_cx_site_casa',$1,'seed_gf_3','Casa Yard Expansion','CAS-Y1','Atlas Heavy',
		 '06:00','20:00','Africa/Casablanca',true,'Metro yard works',$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	effFrom := now.Add(-30 * 24 * time.Hour)
	return must(`
		INSERT INTO construction_assignments (
			id, tenant_id, worksite_id, vehicle_id, starts_at, ends_at, created_at, updated_at
		) VALUES
		('seed_cx_asg_1',$1,'seed_cx_site_tng',$2,$4,NULL,$5,$5),
		('seed_cx_asg_2',$1,'seed_cx_site_casa',$3,$4,NULL,$5,$5)`,
		tenant, VehConstruction, VehChaosOOS, effFrom, now)
}

func seedRentalRegistry(must seedFn, tenant string, now time.Time) error {
	if err := must(`
		INSERT INTO rental_customers (id, tenant_id, name, email, phone, national_id, license_no, notes, created_at, updated_at) VALUES
		('seed_rcu_1',$1,'Karim Alaoui','karim.alaoui@example.ma','+212661200001','AB123456','MA-B-200001','Corporate renter',$2,$2),
		('seed_rcu_2',$1,'Société Maroc Export','contact@mexport.ma','+212522300002','RC-998877','','Fleet customer',$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO rental_rate_plans (
			id, tenant_id, name, currency, daily_cents, hourly_cents, per_km_cents,
			overtime_cents, excess_km_cents, included_km_per_day, active, notes, created_at, updated_at
		) VALUES
		('seed_rrp_1',$1,'Standard Van MAD','MAD',45000,6500,250,9000,350,200,true,'Daily van rate',$2,$2),
		('seed_rrp_2',$1,'Heavy Truck MAD','MAD',120000,15000,500,18000,600,150,true,'Heavy daily rate',$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	startAt := now.Add(-48 * time.Hour)
	endAt := now.Add(72 * time.Hour)
	if err := must(`
		INSERT INTO rental_agreements (
			id, tenant_id, customer_id, vehicle_id, rate_plan_id, branch_id, status,
			start_at, end_at, deposit_cents, currency, odo_baseline_km, fuel_baseline, notes, created_at, updated_at
		) VALUES
		('seed_rag_1',$1,'seed_rcu_1',$2,'seed_rrp_1','seed_br_casa','active',$3,$4,500000,'MAD',48200,'3/4','Active rental — Marrakech',$5,$5),
		('seed_rag_2',$1,'seed_rcu_2','','seed_rrp_2','seed_br_casa','draft',NULL,NULL,1000000,'MAD',NULL,'','Draft heavy truck agreement',$5,$5)`,
		tenant, VehRental, startAt, endAt, now); err != nil {
		return err
	}
	return must(`
		INSERT INTO rental_vehicle_blocks (id, tenant_id, vehicle_id, agreement_id, kind, start_at, end_at, notes, created_at) VALUES
		('seed_rvb_1',$1,$2,'seed_rag_1','reserved',$3,$4,'Rental block for active agreement',$5)`,
		tenant, VehRental, startAt, endAt, now)
}

func seedImmobilizeRegistry(must seedFn, tenant string, now time.Time) error {
	return must(`
		INSERT INTO immobilize_tenant_policy (tenant_id, two_person_required, school_allowed, updated_at) VALUES
		($1,false,true,$2)
		ON CONFLICT (tenant_id) DO UPDATE SET school_allowed=true, updated_at=EXCLUDED.updated_at`,
		tenant, now)
}

func seedSchoolRegistry(must seedFn, tenant string, now time.Time) error {
	casaLat, casaLng := PlaceCasaCentre[0], PlaceCasaCentre[1]
	califLat, califLng := PlaceMarjaneCalifornie[0], PlaceMarjaneCalifornie[1]
	anfaLat, anfaLng := PlaceAnfa[0], PlaceAnfa[1]
	schoolLat, schoolLng := PlaceSchoolGate[0], PlaceSchoolGate[1]

	if err := must(`
		INSERT INTO school_students (
			id, tenant_id, first_name, last_name, external_ref, grade, class_name, status,
			medical_notes, notes, created_at, updated_at
		) VALUES
		('seed_sst_1',$1,'Amina','Alaoui','STU-1001','5','5-A','active','Peanut allergy','',$2,$2),
		('seed_sst_2',$1,'Youssef','Benali','STU-1002','5','5-A','active','','',$2,$2),
		('seed_sst_3',$1,'Sara','El Amrani','STU-1003','6','6-B','active','','',$2,$2),
		('seed_sst_4',$1,'Hassan','Idrissi','STU-1004','6','6-B','active','Asthma','',$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_guardians (
			id, tenant_id, name, email, phone, notify_email, notify_sms, notify_push,
			notify_boarded, notify_arrival, notify_missed, quiet_hours_start, quiet_hours_end,
			notes, last_invited_at, created_at, updated_at
		) VALUES
		('seed_sgu_1',$1,'Fatima Alaoui','fatima.alaoui@example.ma','+212661100001',true,false,true,
		 true,true,true,'','','',$2,$2,$2),
		('seed_sgu_2',$1,'Karim Benali','karim.benali@example.ma','+212661100002',true,false,true,
		 true,true,true,'','','',NULL,$2,$2),
		('seed_sgu_3',$1,'Leila El Amrani','leila.elamrani@example.ma','+212661100003',true,false,true,
		 true,true,true,'','','',NULL,$2,$2),
		('seed_sgu_4',$1,'Nadia Idrissi','nadia.idrissi@example.ma','+212661100006',true,false,true,
		 true,true,true,'','','',NULL,$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_guardian_links (id, tenant_id, student_id, guardian_id, relationship, primary_contact, created_at) VALUES
		('seed_sgl_1',$1,'seed_sst_1','seed_sgu_1','mother',true,$2),
		('seed_sgl_2',$1,'seed_sst_2','seed_sgu_2','father',true,$2),
		('seed_sgl_3',$1,'seed_sst_3','seed_sgu_3','mother',true,$2),
		('seed_sgl_4',$1,'seed_sst_4','seed_sgu_4','mother',true,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_routes (id, tenant_id, name, code, direction, active, notes, created_at, updated_at) VALUES
		('seed_srt_1',$1,'Casa Morning A','CMA','outbound',true,'Primary morning — dedicated school bus',$2,$2),
		('seed_srt_3',$1,'Casa Afternoon A','CAA','inbound',true,'Afternoon return — dedicated school bus',$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_stops (
			id, tenant_id, route_id, seq, name, site_id, lat, lng, window_start, window_end,
			geofence_id, radius_m, notes, created_at, updated_at
		) VALUES
		('seed_ssp_1',$1,'seed_srt_1',0,'Depot Casa','seed_site_1',$2,$3,'07:15','07:25','',80,'',$9,$9),
		('seed_ssp_2',$1,'seed_srt_1',1,'Californie Stop','',$4,$5,'07:35','07:45','seed_gf_stop_calif',60,'',$9,$9),
		('seed_ssp_3',$1,'seed_srt_1',2,'Anfa Corner','',$6,$7,'07:45','07:55','',50,'',$9,$9),
		('seed_ssp_4',$1,'seed_srt_1',3,'School Gate','',$8,$10,'07:55','08:05','',50,'',$9,$9)`,
		tenant, casaLat, casaLng, califLat, califLng, anfaLat, anfaLng, schoolLat, now, schoolLng); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_stop_passengers (stop_id, tenant_id, student_id) VALUES
		('seed_ssp_1',$1,'seed_sst_1'),
		('seed_ssp_2',$1,'seed_sst_2'),
		('seed_ssp_2',$1,'seed_sst_3'),
		('seed_ssp_3',$1,'seed_sst_4')`,
		tenant); err != nil {
		return err
	}
	effFrom := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	effTo := effFrom.AddDate(0, 6, 0)
	if err := must(`
		INSERT INTO school_route_assignments (
			id, tenant_id, route_id, vehicle_id, driver_id, status, effective_from, effective_to, notes, created_at, updated_at
		) VALUES
		('seed_sra_1',$1,'seed_srt_1',$2,'seed_drv_1','active',$4,$5,'Morning A — school bus only',$6,$6),
		('seed_sra_2',$1,'seed_srt_3',$3,'seed_drv_2','active',$4,$5,'Afternoon A — school bus only',$6,$6)`,
		tenant, VehSchoolMorning, VehSchoolAfternoon, effFrom, effTo, now); err != nil {
		return err
	}
	return must(`
		INSERT INTO school_tenant_settings (
			tenant_id, position_source, precision_m, share_medical_with_driver, auto_board,
			corridor_radius_m, arrival_imminent_m, notify_parent_on_deviation, updated_at
		) VALUES ($1,'hybrid',50,false,false,200,500,true,$2)
		ON CONFLICT (tenant_id) DO UPDATE SET updated_at = EXCLUDED.updated_at`,
		tenant, now)
}
