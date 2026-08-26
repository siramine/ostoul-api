package simfixture

import "time"

func seedExpandedFixtures(must seedFn, tenant string, now time.Time, plate map[string]string) error {
	if err := must(`
		UPDATE tenants
		SET report_header='Atlas Transport Operations', report_footer='Seeded demo tenant for Ostoul'
		WHERE id=$1`,
		tenant); err != nil {
		return err
	}

	if err := must(`
		UPDATE vehicles
		SET payload_capacity_kg = CASE id
			WHEN $1 THEN 1200
			WHEN $2 THEN 3500
			WHEN $3 THEN 18000
			WHEN $4 THEN 1600
			WHEN $5 THEN 22000
			WHEN $6 THEN 18000
			WHEN $7 THEN 900
			WHEN $8 THEN 3800
			WHEN $9 THEN 1400
			WHEN $10 THEN 1400
			WHEN $11 THEN 7000
			ELSE payload_capacity_kg
		END,
		school_position_source = CASE WHEN id=$1 THEN 'phone' ELSE school_position_source END`,
		VehDispatch, VehColdChilled, VehConstruction, VehFieldService, VehRental,
		VehChaosOOS, VehWasteB, VehColdFrozen, VehSchoolMorning, VehSchoolAfternoon, VehWasteA); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO assets (id, tenant_id, name, type, plate, assigned_vehicle, site, status) VALUES
		('seed_ast_1',$1,'Flatbed Trailer A','trailer','TR-2041',$2,'Casablanca DC','active'),
		('seed_ast_2',$1,'Portable Reefer Gen','equipment','GEN-9002',$3,'Kenitra Staging','active')`,
		tenant, VehDispatch, VehColdChilled); err != nil {
		return err
	}
	if err := must(`UPDATE vehicles SET hitch_asset_id='seed_ast_1' WHERE id=$1 AND tenant_id=$2`, VehDispatch, tenant); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO co_driver_pairs (id, tenant_id, primary_driver, co_driver, vehicle, effective_from, effective_to, status) VALUES
		('seed_cop_1',$1,'seed_drv_1','seed_drv_2',$2,'2026-08-01','2026-12-31','active')`,
		tenant, plate[VehSchoolMorning]); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO maintenance_vendors (id, tenant_id, name, contact, phone, email, address, notes, created_at, updated_at) VALUES
		('seed_mv_1',$1,'Atlas Garage Casa','Samir Bennis','+212522440010','service@atlasgarage.ma','Ain Sebaa, Casablanca','Primary PM vendor',$2,$2),
		('seed_mv_2',$1,'ColdTech Maroc','Nadia El Idrissi','+212537770020','support@coldtech.ma','Rabat Technopolis','Reefer specialist',$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO maintenance_templates (
			id, tenant_id, name, service_type, priority, interval_days, interval_km, interval_hours,
			default_vendor_id, notes, active, created_at, updated_at
		) VALUES
		('seed_mt_1',$1,'Quarterly PM','Preventive Maintenance','Medium',90,12000,0,'seed_mv_1','Standard fleet PM',true,$2,$2),
		('seed_mt_2',$1,'Reefer Calibration','Cold Chain','High',180,0,0,'seed_mv_2','Refrigerated unit inspection',true,$2,$2),
		('seed_mt_3',$1,'Excavator service hours','Construction PM','High',0,0,250,'seed_mv_1','Hour-meter based service',true,$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO maintenance_hour_schedules (
			id, tenant_id, vehicle_id, template_id, next_due_hours, last_service_hours, last_work_order_id, active, created_at, updated_at
		) VALUES
		('seed_mhs_1',$1,$2,'seed_mt_3',8500,8250,'seed_wo_2',true,$3,$3)`,
		tenant, VehConstruction, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO work_orders (
			id, tenant_id, vehicle, type, priority, due, assignee, status, cost,
			vendor_id, template_id, approval_status, vehicle_id, invoice_storage_key, invoice_name,
			odometer_due, meter_interval_km, blocks_dispatch, engine_hours_due, meter_interval_hours,
			source_fault_code
		) VALUES
		('seed_wo_1',$1,$2,'DTC C0035 — ABS wheel speed sensor (LF)','High','Today 16:00','Atlas Garage Casa','open','2200 MAD',
		 'seed_mv_1','seed_mt_1','pending','seed_veh_6','','',128000,12000,true,0,0,'C0035'),
		('seed_wo_2',$1,$3,'250h service','High','Tomorrow 10:00','Atlas Garage Casa','in_progress','4800 MAD',
		 'seed_mv_1','seed_mt_3','approved','seed_veh_3','','',0,0,false,8500,250,''),
		('seed_wo_3',$1,$4,'DTC P0300 — random/multiple misfire','High',$5,'Atlas Garage Casa','open','1800 MAD',
		 'seed_mv_1','','draft',$6,'','',0,0,false,0,0,'P0300')`,
		tenant, plate[VehChaosOOS], plate[VehConstruction], plate[VehDispatch],
		now.Add(3*24*time.Hour).Format("2006-01-02"), VehDispatch); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO work_order_lines (
			id, tenant_id, work_order_id, kind, description, quantity, unit_cost, currency, created_at
		) VALUES
		('seed_wol_1',$1,'seed_wo_1','parts','ABS sensor LF',1,850,'MAD',$2),
		('seed_wol_2',$1,'seed_wo_1','labour','ABS diagnostic + fit',2,300,'MAD',$2),
		('seed_wol_3',$1,'seed_wo_2','labour','250h service labour',6,400,'MAD',$2),
		('seed_wol_4',$1,'seed_wo_3','labour','Misfire diagnosis',1,450,'MAD',$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO maintenance_reminder_settings (tenant_id, days_before, recipients, active, last_run_at, updated_at)
		VALUES ($1,10,ARRAY['ops@atlas-transport.ma','dispatcher@atlas-transport.ma'],true,$2,$2)`,
		tenant, now.Add(-24*time.Hour)); err != nil {
		return err
	}

	// COMP-08: active fault codes across risk bands + timeline history + one linked WO each.
	if err := must(`
		UPDATE vehicle_current_state SET
			fault_codes = v.codes::jsonb,
			fault_updated_at = $2,
			attributes = COALESCE(attributes, '{}'::jsonb) || jsonb_build_object('dtcs', v.codes::jsonb)
		FROM (VALUES
			($3::text, '["P0300","P0420"]'),
			($4::text, '["C0035"]'),
			($5::text, '["U0100"]'),
			($6::text, '["P0128"]'),
			($7::text, '["ENGINE_OVERHEAT"]'),
			($8::text, '["B0001"]')
		) AS v(vehicle_id, codes)
		WHERE vehicle_current_state.tenant_id = $1
		  AND vehicle_current_state.vehicle_id = v.vehicle_id`,
		tenant, now,
		VehDispatch, VehChaosOOS, VehConstruction, VehColdChilled, VehFieldService, VehWasteA,
	); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO device_diagnostic_events (id, tenant_id, device_id, vehicle_id, at, kind, summary, attrs) VALUES
		('seed_dde_fault_1',$1,'seed_dev_1',$2,$3,'fault_code','Fault code active: P0300',
		 '{"code":"P0300","risk":"high","category":"engine"}'::jsonb),
		('seed_dde_fault_1b',$1,'seed_dev_1',$2,$4,'fault_code','Fault code active: P0300',
		 '{"code":"P0300","risk":"high","category":"engine"}'::jsonb),
		('seed_dde_fault_2',$1,'seed_dev_1',$2,$5,'fault_code','Fault code active: P0420',
		 '{"code":"P0420","risk":"medium","category":"emissions"}'::jsonb),
		('seed_dde_fault_3',$1,'seed_dev_6',$6,$7,'fault_code','Fault code active: C0035',
		 '{"code":"C0035","risk":"high","category":"brakes"}'::jsonb),
		('seed_dde_fault_4',$1,'seed_dev_3',$8,$9,'fault_code','Fault code active: U0100',
		 '{"code":"U0100","risk":"high","category":"network"}'::jsonb),
		('seed_dde_fault_5',$1,'seed_dev_2',$10,$11,'fault_code','Fault code active: P0128',
		 '{"code":"P0128","risk":"low","category":"engine"}'::jsonb),
		('seed_dde_fault_6',$1,'seed_dev_4',$12,$13,'fault_code','Fault code active: ENGINE_OVERHEAT',
		 '{"code":"ENGINE_OVERHEAT","risk":"critical","category":"engine"}'::jsonb),
		('seed_dde_fault_7',$1,'seed_dev_11',$14,$15,'fault_code','Fault code active: B0001',
		 '{"code":"B0001","risk":"medium","category":"body"}'::jsonb),
		('seed_dde_fault_clr',$1,'seed_dev_5',$16,$17,'fault_cleared','Fault code cleared: P0171',
		 '{"code":"P0171"}'::jsonb)`,
		tenant,
		VehDispatch, now.Add(-5*24*time.Hour), now.Add(-2*time.Hour), now.Add(-30*time.Hour),
		VehChaosOOS, now.Add(-18*time.Hour),
		VehConstruction, now.Add(-6*time.Hour),
		VehColdChilled, now.Add(-3*24*time.Hour),
		VehFieldService, now.Add(-45*time.Minute),
		VehWasteA, now.Add(-12*time.Hour),
		VehRental, now.Add(-4*time.Hour),
	); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO driver_documents (
			id, tenant_id, driver_id, kind, label, expiry, storage_key, original_name, mime_type, size_bytes, notes, created_at
		) VALUES
		('seed_ddoc_1',$1,'seed_drv_1','license','Driver licence','2027-05-15','seed/driver/licence-youssef.pdf','licence-youssef.pdf','application/pdf',10240,'Category C',$2),
		('seed_ddoc_2',$1,'seed_drv_2','medical','Medical certificate','2026-12-31','seed/driver/medical-salma.pdf','medical-salma.pdf','application/pdf',8192,'Annual fitness',$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO driver_training (
			id, tenant_id, driver_id, course_name, provider, completed_at, expires_at, notes, created_at, updated_at
		) VALUES
		('seed_dtr_1',$1,'seed_drv_1','Defensive Driving','CNSS Fleet Academy','2026-06-20','2027-06-20','Annual refresher',$2,$2),
		('seed_dtr_2',$1,'seed_drv_2','Cold chain handling','ColdTech Maroc','2026-05-03','2027-05-03','Reefer handling basics',$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO driver_incidents (
			id, tenant_id, driver_id, occurred_at, severity, category, description, status, notes, created_at, updated_at
		) VALUES
		('seed_dinc_1',$1,'seed_drv_3','2026-07-19T09:15:00Z','medium','speeding','Speed alert escalated on Tangier corridor','reviewed','Coaching assigned',$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO driver_reminder_settings (tenant_id, days_before, recipients, active, last_run_at, updated_at)
		VALUES ($1,21,ARRAY['ops@atlas-transport.ma'],true,$2,$2)`,
		tenant, now.Add(-48*time.Hour)); err != nil {
		return err
	}

	dispatchStart := now.Add(2 * time.Hour)
	dispatchEnd := now.Add(7 * time.Hour)
	if err := must(`
		INSERT INTO job_failure_reasons (id, tenant_id, code, label, active, created_at, updated_at) VALUES
		('seed_jfr_1',$1,'customer_closed','Customer location closed',true,$2,$2),
		('seed_jfr_2',$1,'no_access','Unable to access site',true,$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO job_templates (
			id, tenant_id, name, customer_name, priority, notes, branch_id,
			required_payload_kg, required_license_class, stops_json, active, created_at, updated_at
		) VALUES
		('seed_jtpl_1',$1,'Pharma shuttle','Atlas Pharma','High','Dispatch demo template','seed_br_casa',
		 500,'B',
		 '[{"kind":"pickup","address":"Casablanca DC","lat":33.5892,"lng":-7.6328},{"kind":"delivery","address":"Rabat Hub","lat":34.0181,"lng":-6.8355}]'::jsonb,
		 true,$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO job_recurring_schedules (
			id, tenant_id, template_id, name, interval_days, next_run_at, active, last_run_at, created_at, updated_at
		) VALUES
		('seed_jsch_1',$1,'seed_jtpl_1','Weekday pharma shuttle',1,$2,true,$3,$4,$4)`,
		tenant, now.Add(24*time.Hour), now.Add(-24*time.Hour), now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO jobs (
			id, tenant_id, reference, customer_name, priority, status, vehicle_id, driver_id, asset_id,
			scheduled_start, scheduled_end, notes, created_by, updated_at, branch_id,
			template_id, required_payload_kg, required_license_class, quoted_revenue
		) VALUES
		('seed_job_1',$1,'JOB-SEED-001','Atlas Pharma','High','assigned','seed_veh_1','seed_drv_1','seed_ast_1',
		 $2,$3,'Dispatch seed with tracking/POD coverage','user_dispatcher',$4,'seed_br_casa',
		 'seed_jtpl_1',500,'B',850)`,
		tenant, dispatchStart, dispatchEnd, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO job_stops (
			id, tenant_id, job_id, seq, kind, site_id, address, lat, lng, window_start, window_end, status, eta_at, geofence_id, late_notified
		) VALUES
		('seed_jstop_1',$1,'seed_job_1',0,'pickup','seed_site_1','Casablanca DC',33.5892,-7.6328,$2,$2,'completed',$2,'seed_gf_1',false),
		('seed_jstop_2',$1,'seed_job_1',1,'waypoint','','Mohammedia waypoint',33.6866,-7.3830,$3,$3,'pending',$3,'',false),
		('seed_jstop_3',$1,'seed_job_1',2,'delivery','seed_site_3','Rabat Hub',34.0181,-6.8355,$3,$4,'pending',$3,'seed_gf_stop_rabat',false)`,
		tenant, dispatchStart, dispatchStart.Add(45*time.Minute), dispatchEnd); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO job_events (id, tenant_id, job_id, stop_id, type, actor_id, payload, at) VALUES
		('seed_jevt_1',$1,'seed_job_1','','job.created','user_dispatcher','{"reference":"JOB-SEED-001"}'::jsonb,$2),
		('seed_jevt_2',$1,'seed_job_1','','job.assigned','user_dispatcher','{"vehicleId":"seed_veh_1","driverId":"seed_drv_1"}'::jsonb,$2),
		('seed_jevt_3',$1,'seed_job_1','seed_jstop_1','job.stop_completed','user_driver','{"stopId":"seed_jstop_1"}'::jsonb,$3)`,
		tenant, now.Add(-2*time.Hour), now.Add(-30*time.Minute)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO job_pods (
			id, tenant_id, job_id, stop_id, signed_by, notes, photo_key, signature_key, lat, lng, captured_at, captured_by
		) VALUES
		('seed_jpod_1',$1,'seed_job_1','seed_jstop_1','Depot Clerk','Loaded and sealed','seed/pod/photo-1.jpg','seed/pod/sign-1.png',33.5892,-7.6328,$2,'user_driver')`,
		tenant, now.Add(-25*time.Minute)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO tracking_links (
			id, tenant_id, job_id, token_hash, created_by, created_at, expires_at, revoked_at,
			visibility_hours, location_precision_m, show_pod, show_vehicle_approx, label
		) VALUES
		('seed_tl_1',$1,'seed_job_1','seed-track-token-hash','user_dispatcher',$2,$3,NULL,72,200,true,true,'Customer live link')`,
		tenant, now.Add(-10*time.Minute), now.Add(72*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO tracking_link_views (id, link_id, tenant_id, viewed_at, ip_hash, user_agent_hash) VALUES
		('seed_tlv_1','seed_tl_1',$1,$2,'iphash-demo','uahash-demo')`,
		tenant, now.Add(-5*time.Minute)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO fuel_logs (id, tenant_id, vehicle_id, job_id, liters, cost_mad, odometer, receipt_key, notes, logged_by, logged_at) VALUES
		('seed_flog_1',$1,'seed_veh_1','seed_job_1',72,980,124120,'seed/fuel/receipt-1.jpg','Variance within tolerance','user_dispatcher',$2)`,
		tenant, now.Add(-6*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO driver_shifts (id, tenant_id, driver_id, start_at, end_at, status, notes) VALUES
		('seed_shift_1',$1,'seed_drv_1',$2,$3,'available','Dispatch morning shift')`,
		tenant, now.Add(-3*time.Hour), now.Add(5*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO driver_messages (id, tenant_id, driver_id, body, channel, status, created_by, created_at, job_id, direction, read_at) VALUES
		('seed_msg_1',$1,'seed_drv_1','Customer requested unloading from rear gate.','inbox','delivered','user_dispatcher',$2,'seed_job_1','to_driver',NULL)`,
		tenant, now.Add(-70*time.Minute)); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO school_calendar_exceptions (
			id, tenant_id, exception_date, kind, route_id, alt_route_id, name, notes, created_at, updated_at
		) VALUES
		('seed_sce_1',$1,$2::date,'no_service','','','National holiday','Whole-tenant closure',$3,$3),
		('seed_sce_2',$1,$4::date,'alt_route','seed_srt_1','seed_srt_3','Afternoon fallback','Use return route for pickup drill',$3,$3)`,
		tenant, now.AddDate(0, 0, 7).Format("2006-01-02"), now, now.AddDate(0, 0, 1).Format("2006-01-02")); err != nil {
		return err
	}
	runDate := now.Format("2006-01-02")
	if err := must(`
		INSERT INTO school_runs (
			id, tenant_id, assignment_id, route_id, vehicle_id, driver_id, run_date, status,
			started_at, completed_at, notes, sos_alert_id, created_at, updated_at
		) VALUES
		('seed_srn_1',$1,'seed_sra_1','seed_srt_1','seed_veh_9','seed_drv_1',$2::date,'in_progress',$3,NULL,'Morning route in progress','',$4,$4),
		('seed_srn_2',$1,'seed_sra_2','seed_srt_3','seed_veh_10','seed_drv_2',$2::date,'scheduled',NULL,NULL,'Afternoon route ready','',$4,$4),
		('seed_srn_y1',$1,'seed_sra_1','seed_srt_1','seed_veh_9','seed_drv_1',$5::date,'completed',$6,$7,'Yesterday completed route','',$4,$4)`,
		tenant, runDate, now.Add(-90*time.Minute), now, now.AddDate(0, 0, -1).Format("2006-01-02"),
		now.Add(-25*time.Hour), now.Add(-24*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_run_stops (run_id, stop_id, tenant_id, seq, status, arrived_at, departed_at) VALUES
		('seed_srn_1','seed_ssp_1',$1,0,'departed',$2,$3),
		('seed_srn_1','seed_ssp_2',$1,1,'arrived',$4,NULL),
		('seed_srn_1','seed_ssp_3',$1,2,'pending',NULL,NULL),
		('seed_srn_1','seed_ssp_4',$1,3,'pending',NULL,NULL),
		('seed_srn_y1','seed_ssp_1',$1,0,'departed',$5,$6),
		('seed_srn_y1','seed_ssp_2',$1,1,'departed',$7,$8),
		('seed_srn_y1','seed_ssp_3',$1,2,'departed',$9,$10),
		('seed_srn_y1','seed_ssp_4',$1,3,'departed',$11,$12)`,
		tenant,
		now.Add(-90*time.Minute), now.Add(-85*time.Minute),
		now.Add(-20*time.Minute),
		now.Add(-25*time.Hour), now.Add(-24*time.Hour-55*time.Minute),
		now.Add(-24*time.Hour-35*time.Minute), now.Add(-24*time.Hour-30*time.Minute),
		now.Add(-24*time.Hour-20*time.Minute), now.Add(-24*time.Hour-15*time.Minute),
		now.Add(-24*time.Hour-5*time.Minute), now.Add(-24*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_attendance (
			id, tenant_id, run_id, student_id, stop_id, action, source, note, recorded_at, idempotency_key, created_at
		) VALUES
		('seed_sat_1',$1,'seed_srn_y1','seed_sst_1','seed_ssp_1','board','driver_app','On time',$2,'seed-att-1',$2),
		('seed_sat_2',$1,'seed_srn_y1','seed_sst_2','seed_ssp_2','board','driver_app','',$3,'seed-att-2',$3),
		('seed_sat_3',$1,'seed_srn_y1','seed_sst_1','seed_ssp_4','alight','driver_app','',$4,'seed-att-3',$4)`,
		tenant, now.Add(-25*time.Hour), now.Add(-24*time.Hour-35*time.Minute), now.Add(-24*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_share_links (
			id, tenant_id, student_id, guardian_id, token_hash, label, precision_m, expires_at, revoked_at, last_viewed_at, created_by, created_at, updated_at
		) VALUES
		('seed_ssl_1',$1,'seed_sst_1','seed_sgu_1','seed-school-share-token','Grandparent link',200,$2,NULL,$3,'user_admin',$4,$4)`,
		tenant, now.Add(14*24*time.Hour), now.Add(-3*time.Hour), now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO mobile_push_tokens (id, tenant_id, subject_type, subject_id, platform, token, app_id, created_at, updated_at) VALUES
		('seed_mpt_1',$1,'driver_user','user_driver','android','seed-driver-push-token','ostoul_driver',$2,$2),
		('seed_mpt_2',$1,'guardian','seed_sgu_1','ios','seed-parent-push-token','school_parent',$2,$2)`,
		tenant, now); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO rental_agreement_geofences (agreement_id, tenant_id, geofence_id) VALUES
		('seed_rag_1',$1,'seed_gf_1')`,
		tenant); err != nil {
		return err
	}
	if err := must(`
		UPDATE rental_agreements
		SET mileage_limit_km=800, overdue_grace_minutes=90
		WHERE id='seed_rag_1' AND tenant_id=$1`,
		tenant); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO rental_checkouts (
			id, tenant_id, agreement_id, checked_out_at, odo_km, fuel_level, photo_keys, signature_key, checklist, notes, created_by, created_at
		) VALUES
		('seed_rco_1',$1,'seed_rag_1',$2,48200,'3/4','["seed/rental/checkout-1.jpg"]'::jsonb,'seed/rental/checkout-sign.png',
		 '{"body":"ok","tyres":"ok"}'::jsonb,'Customer handoff complete','user_dispatcher',$2)`,
		tenant, now.Add(-47*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO rental_usage_charges (id, tenant_id, agreement_id, kind, label, quantity, unit_cents, amount_cents, currency, meta, created_at) VALUES
		('seed_ruc_1',$1,'seed_rag_1','base','Base rental',3,45000,135000,'MAD','{}'::jsonb,$2),
		('seed_ruc_2',$1,'seed_rag_1','excess_km','Extra mileage',32,350,11200,'MAD','{"includedKm":600,"actualKm":632}'::jsonb,$2)`,
		tenant, now.Add(-2*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO rental_limit_breaches (
			id, tenant_id, agreement_id, kind, geofence_id, distance_km, limit_km, detail, alert_id, dedupe_key, occurred_at, created_at
		) VALUES
		('seed_rlb_1',$1,'seed_rag_1','mileage','','632',800,'{"odometerKm":48832}'::jsonb,'','seed-rag-1-mileage',$2,$2)`,
		tenant, now.Add(-90*time.Minute)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO rental_renter_reviews (
			id, tenant_id, agreement_id, customer_id, vehicle_id, punctuality, cleanliness, communication, vehicle_respect,
			comment, overall_score, created_by, visibility, created_at
		) VALUES
		('seed_rrv_1',$1,'seed_rag_1','seed_rcu_1','seed_veh_5',4,5,4,5,'Vehicle returned clean and early',4.50,'user_admin','visible',$2)`,
		tenant, now.Add(-30*time.Minute)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO rental_renter_review_flags (
			id, tenant_id, review_id, reason, notes, status, created_by, resolved_by, resolved_at, created_at
		) VALUES
		('seed_rrf_1',$1,'seed_rrv_1','language','Check comment wording','resolved','user_dispatcher','user_admin',$2,$2)`,
		tenant, now.Add(-20*time.Minute)); err != nil {
		return err
	}
	if err := must(`
		UPDATE rental_customers
		SET review_count=1, completed_agreement_count=1, avg_punctuality=4.00, avg_cleanliness=5.00,
			avg_communication=4.00, avg_vehicle_respect=5.00, avg_overall=4.50, rating_updated_at=$2
		WHERE id='seed_rcu_1' AND tenant_id=$1`,
		tenant, now.Add(-20*time.Minute)); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO ifta_crossings (id, tenant_id, plate, from_juris, to_juris, date, odo) VALUES
		('seed_ifta_1',$1,$2,'MA-CAS','MA-RBA',$3,'124120')`,
		tenant, plate[VehDispatch], now.Format("2006-01-02")); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO webhooks (id, tenant_id, name, endpoint, events, active, success_rate, last_delivery, deliveries, signing_secret) VALUES
		('seed_wh_1',$1,'ERP bridge','https://example.invalid/webhooks/ostoul','job.created,job.status_changed,temp_excursion',true,98.5,'5m ago',24,'seed-signing-secret')`,
		tenant); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO webhook_deliveries (
			id, tenant_id, webhook_id, event_type, payload, status, attempts, created_at, delivered_at,
			http_status, last_error, next_attempt_at
		) VALUES
		('seed_whd_1',$1,'seed_wh_1','job.created','{"jobId":"seed_job_1"}'::jsonb,'delivered',1,$2,$3,200,'',$3)`,
		tenant, now.Add(-15*time.Minute), now.Add(-14*time.Minute)); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO ota_campaigns (
			id, tenant_id, name, model, firmware, targets, progress, success, failed, status, created_by
		) VALUES
		('seed_ota_1',$1,'FMC130 August rollout','FMC130','03.28.07.Rev.00',2,50,1,0,'in_progress','user_admin')`,
		tenant); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO ota_campaign_devices (
			campaign_id, tenant_id, device_id, serial, state, message, updated_at, command_id, sent_at, terminal_at
		) VALUES
		('seed_ota_1',$1,'seed_dev_1','OST-8821','succeeded','Ack from Traccar',$2,'cmd-001',$3,$4),
		('seed_ota_1',$1,'seed_dev_2','OST-7710','sent','Queued for ack',$2,'cmd-002',$3,NULL)`,
		tenant, now, now.Add(-10*time.Minute), now.Add(-8*time.Minute)); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO hardware_stock_items (
			id, tenant_id, site_id, sku, model, serial, imei, status, device_id, vehicle_id, sim_id, reserved_for, notes, created_at, updated_at
		) VALUES
 		('seed_hsi_1',$1,'seed_site_1','TEL-FMC130','FMC130','STK-2001','356938035649001','in_stock',NULL,NULL,'seed_hss_1','','Ready for install',$2,$2),
		('seed_hsi_2',$1,'seed_site_2','TEL-FMC130','FMC130','STK-2002','356938035649002','assigned','seed_dev_1','seed_veh_1','seed_hss_2','seed_veh_1','Installed on dispatch van',$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO hardware_stock_sims (
			id, tenant_id, site_id, iccid, msisdn, carrier, status, item_id, device_id, reserved_for, notes, created_at, updated_at
		) VALUES
 		('seed_hss_1',$1,'seed_site_1','892120000000000001','+212700000001','Orange','in_stock','seed_hsi_1',NULL, '', 'Spare SIM',$2,$2),
		('seed_hss_2',$1,'seed_site_2','892120000000000002','+212700000002','Maroc Telecom','assigned','seed_hsi_2','seed_dev_1','seed_veh_1','Live dispatch unit',$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO installation_sessions (
			id, tenant_id, device_id, vehicle_id, installer_user_id, status, started_at, finished_at,
			lat, lng, notes, report_key, checklist, created_at, updated_at
		) VALUES
		('seed_ins_1',$1,'seed_dev_1','seed_veh_1','user_ops','completed',$2,$3,33.5892,-7.6328,
		 'Completed during workshop intake','seed/install/report-1.html',
		 '[{"id":"imei","status":"passed"},{"id":"vehicle","status":"passed"},{"id":"assign","status":"passed"},{"id":"gps","status":"passed"},{"id":"result","status":"passed"}]'::jsonb,
		 $2,$3)`,
		tenant, now.Add(-7*24*time.Hour), now.Add(-7*24*time.Hour+45*time.Minute)); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO support_tickets (
			id, tenant_id, subject, description, severity, status, assignee_user_id, vehicle_id, device_id,
			sla_due_at, resolved_at, created_by, created_at, updated_at
		) VALUES
		('seed_st_1',$1,'Tracker intermittently offline','Vehicle dropped heartbeats twice this week','high','in_progress',
		 'user_ops','seed_veh_6','seed_dev_6',$2,NULL,'user_dispatcher',$3,$3)`,
		tenant, now.Add(6*time.Hour), now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO support_ticket_notes (id, tenant_id, ticket_id, author_user_id, body, internal, created_at) VALUES
		('seed_stn_1',$1,'seed_st_1','user_ops','Asked vendor to verify external power harness.',true,$2)`,
		tenant, now.Add(-40*time.Minute)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO device_warranties (id, tenant_id, device_id, starts_at, ends_at, provider, terms, status, created_at, updated_at) VALUES
		('seed_war_1',$1,'seed_dev_6',$2,$3,'Teltonika Maroc','24 month replacement','active',$4,$4)`,
		tenant, now.AddDate(-1, 0, 0), now.AddDate(1, 0, 0), now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO rma_cases (
			id, tenant_id, warranty_id, device_id, status, reason, cost_cents, currency, replacement_device_id,
			notes, opened_by, created_at, updated_at
		) VALUES
 		('seed_rma_1',$1,'seed_war_1','seed_dev_6','open','Battery no longer holds charge',0,'MAD',NULL,
		 'Awaiting vendor triage','user_ops',$2,$2)`,
		tenant, now.Add(-3*time.Hour)); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO notifications (id, tenant_id, user_id, channel, title, body, source_type, source_id, read_at, created_at) VALUES
		('seed_notif_1',$1,'user_dispatcher','in_app','Dispatch job assigned','JOB-SEED-001 assigned to Youssef','job','seed_job_1',NULL,$2),
		('seed_notif_2',$1,'user_admin','in_app','Maintenance approval pending','ABS / C0035 work order needs approval','work_order','seed_wo_1',NULL,$2),
		('seed_notif_2b',$1,'user_admin','in_app','Diagnostic fault triage','ENGINE_OVERHEAT on field van — create WO from Maintenance','vehicle',$3,NULL,$2)`,
		tenant, now.Add(-30*time.Minute), VehFieldService); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO saved_list_views (id, tenant_id, user_id, view_key, name, query, filters, hidden_columns, created_at, updated_at) VALUES
		('seed_view_1',$1,'user_dispatcher','jobs','Today dispatch','','{"status":["assigned","in_progress"],"branchId":"seed_br_casa"}'::jsonb,'[]'::jsonb,$2,$2),
		('seed_view_2',$1,'user_admin','vehicles','Cold chain assets','','{"vehicleIds":["seed_veh_2","seed_veh_8"]}'::jsonb,'["driver"]'::jsonb,$2,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO onboarding_states (tenant_id, version, steps, updated_at) VALUES
		($1,2,'{"fleet":{"status":"done"},"drivers":{"status":"done"},"dispatch":{"status":"done"},"billing":{"status":"done"}}'::jsonb,$2)`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO report_schedules (
			id, tenant_id, name, cadence, timezone, day_of_week, hour_local, locale,
			recipients, include_pdf, active, created_by, created_at, last_run_at, next_run_at
		) VALUES
		('seed_rs_1',$1,'Executive weekly','weekly','Africa/Casablanca',1,8,'en',
		 '[{"email":"admin@atlas-transport.ma","locale":"en","includePdf":true}]'::jsonb,true,true,'user_admin',$2,$3,$4)`,
		tenant, now, now.Add(-7*24*time.Hour), now.Add(7*24*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO report_runs (
			id, schedule_id, tenant_id, status, period_start, period_end, subject, html_body, artifact_key, error, started_at, finished_at, created_at
		) VALUES
		('seed_rrun_1','seed_rs_1',$1,'completed',$2,$3,'Atlas weekly executive report','<h1>Atlas weekly report</h1><p>Seeded report body.</p>','seed/reports/executive-weekly.html','',$4,$5,$5)`,
		tenant, now.Add(-14*24*time.Hour), now.Add(-7*24*time.Hour), now.Add(-7*24*time.Hour+5*time.Minute), now.Add(-7*24*time.Hour+7*time.Minute)); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO api_keys (id, tenant_id, name, prefix, scopes, created, last_used, status, secret_hash) VALUES
		('seed_key_1',$1,'Demo integration','ost_seed_demo_','vehicles.read,jobs.read,jobs.write','2026-08-01','2026-08-18','active','seed-secret-hash')`,
		tenant); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO feature_flags (id, tenant_id, name, env, enabled, rollout_pct, owner, updated) VALUES
		('seed_ff_1',$1,'ota.enabled','prod',true,100,'platform','2026-08-19T00:00:00Z'),
		('seed_ff_2',$1,'experimental.ws_fleet','prod',true,100,'platform','2026-08-19T00:00:00Z')`,
		tenant); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO gdpr_requests (id, tenant_id, type, subject, status, requested, due, error, result_summary, processed_at) VALUES
		('seed_gdpr_1',$1,'export','tenant:org_atlas','completed','2026-08-10T09:00:00Z','2026-08-17T09:00:00Z','','Export package generated','2026-08-10T09:05:00Z')`,
		tenant); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO sso_connections (
			id, tenant_id, name, protocol, status, domain, last_sync, metadata_url, scim_base_url,
			client_id, client_secret, redirect_uri, default_role, scim_token_hash, scim_token_prefix, scim_token_created_at
		) VALUES
		('seed_sso_1',$1,'Atlas Entra ID','oidc','active','atlas-transport.ma','2026-08-18T11:00:00Z',
		 'https://login.microsoftonline.com/common/v2.0/.well-known/openid-configuration',
		 'https://graph.microsoft.com/scim/v2',
		 'atlas-client-id','atlas-client-secret','https://app.ostoul.com/auth/sso/callback','Viewer',
		 'seed-scim-token-hash','scim_seed_demo_', '2026-08-18T10:45:00Z')`,
		tenant); err != nil {
		return err
	}
	// COMP-02 Slice A–D: fuel reconciliation seeds.
	yesterday := now.Add(-24 * time.Hour)
	twoDaysAgo := now.Add(-48 * time.Hour)
	nightFill := yesterday.UTC().Truncate(24 * time.Hour).Add(2 * time.Hour) // 02:00 UTC → outside 06–22 policy
	if err := must(`
		INSERT INTO fuel_card_transactions (
			id, tenant_id, import_id, fuel_log_id, vehicle_id, plate, logged_at,
			liters, cost_mad, odometer, station, card_number, notes, reconciliation_status
		) VALUES
		('seed_ftx_1',$1,'seed_imp_1','','seed_veh_1','45219-A-6',$2,
			45.2, 540.0, 128400, 'Afriquia Ain Sebaa','4532-XXXX-1001','','matched'),
		('seed_ftx_2',$1,'seed_imp_1','','seed_veh_2','22841-B-1',$3,
			62.0, 744.0, 87200, 'Shell Kenitra','4532-XXXX-1002','','unmatched'),
		('seed_ftx_3',$1,'seed_imp_1','','seed_veh_3','51120-C-16',$3,
			80.5, 966.0, 215000, 'TotalEnergies Tangier','4532-XXXX-1003','','volume_mismatch'),
		('seed_ftx_4',$1,'seed_imp_1','','seed_veh_4','33450-D-6',$2,
			38.0, 456.0, 54300, 'Afriquia Rabat','4532-XXXX-1004','','unmatched'),
		('seed_ftx_5',$1,'seed_imp_1','','seed_veh_5','88710-A-7',$4,
			95.0, 1140.0, 342100, 'Shell Marrakech','4532-XXXX-1005','','matched'),
		('seed_ftx_6',$1,'seed_imp_1','','seed_veh_8','19002-A-16',$2,
			55.0, 660.0, 67800, 'TotalEnergies Agadir','4532-XXXX-1006','','dismissed'),
		('seed_ftx_7',$1,'seed_imp_1','','seed_veh_2','22841-B-1',$5,
			120.0, 1440.0, 87500, 'Unknown Station','4532-XXXX-1002','night fill','unmatched')
		ON CONFLICT (id) DO NOTHING`,
		tenant, yesterday, now.Add(-6*time.Hour), twoDaysAgo, nightFill); err != nil {
		return err
	}

	// COMP-09: resolve one fraud row; leave night/unmatched open for exception queue.
	if err := must(`
		UPDATE fuel_card_transactions
		SET fraud_status='resolved', fraud_resolve_note='seed: false positive', fraud_resolved_at=$2, fraud_resolved_by='seed'
		WHERE tenant_id=$1 AND id='seed_ftx_6'`,
		tenant, yesterday); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO fuel_spend_policies (
			tenant_id, allowed_hours_start, allowed_hours_end, allowed_geofence_ids,
			max_odometer_jump_km, volume_mismatch_pct, max_liters_per_txn, updated_at
		) VALUES ($1, 6, 22, '[]'::jsonb, 2000, 30, 100, $2)
		ON CONFLICT (tenant_id) DO UPDATE SET
			allowed_hours_start=EXCLUDED.allowed_hours_start,
			allowed_hours_end=EXCLUDED.allowed_hours_end,
			max_liters_per_txn=EXCLUDED.max_liters_per_txn,
			updated_at=EXCLUDED.updated_at`,
		tenant, now); err != nil {
		return err
	}

	// COMP-10: route cost/km for profitability hints on job route intel.
	if err := must(`
		INSERT INTO dispatch_tenant_settings (
			tenant_id, detour_alert_enabled, detour_corridor_radius_m, detour_min_minutes, route_cost_per_km, updated_at
		) VALUES ($1, false, 300, 5, 2.5, $2)
		ON CONFLICT (tenant_id) DO UPDATE SET
			route_cost_per_km=EXCLUDED.route_cost_per_km,
			updated_at=EXCLUDED.updated_at`,
		tenant, now); err != nil {
		return err
	}

	if err := must(`
		INSERT INTO fuel_fill_events (
			id, tenant_id, vehicle_id, source, detected_at,
			from_pct, to_pct, delta_pct, est_liters, lat, lng, transaction_id
		) VALUES
		('seed_ffe_1',$1,'seed_veh_1','probe_jump',$2,
			32.0, 78.0, 46.0, 43.7, 33.5883, -7.6114, 'seed_ftx_1'),
		('seed_ffe_2',$1,'seed_veh_3','probe_jump',$3,
			15.0, 72.0, 57.0, 68.4, 35.7595, -5.8340, 'seed_ftx_3'),
		('seed_ffe_3',$1,'seed_veh_4','probe_jump',$2,
			22.0, 60.0, 38.0, 36.1, 34.0133, -6.8326, ''),
		('seed_ffe_4',$1,'seed_veh_5','probe_jump',$4,
			10.0, 85.0, 75.0, 93.8, 31.6295, -8.0089, 'seed_ftx_5')
		ON CONFLICT (id) DO NOTHING`,
		tenant, yesterday, now.Add(-6*time.Hour), twoDaysAgo); err != nil {
		return err
	}

	// Idle timeout alerts for fuel-cost attribution (yesterday — keep today free for COMP-07 scores).
	yesterdayIdle := now.Add(-28 * time.Hour)
	if err := must(`
		INSERT INTO alerts (id, tenant_id, severity, type, vehicle_id, status, created_at, resolved_at) VALUES
		('seed_alert_idle_1',$1,'info','idle_timeout','seed_veh_1','resolved',$2,$3),
		('seed_alert_idle_2',$1,'info','idle_timeout','seed_veh_3','resolved',$4,$5),
		('seed_alert_idle_3',$1,'info','idle_timeout','seed_veh_4','resolved',$6,$7)
		ON CONFLICT (id) DO NOTHING`,
		tenant,
		yesterdayIdle, yesterdayIdle.Add(time.Hour),
		yesterdayIdle.Add(2*time.Hour), yesterdayIdle.Add(5*time.Hour),
		yesterdayIdle.Add(3*time.Hour), yesterdayIdle.Add(210*time.Minute),
	); err != nil {
		return err
	}

	// COMP-07: scored safety alerts + daily scores + coaching SLA queue.
	if err := seedDriverSafetyProgram(must, tenant, now); err != nil {
		return err
	}

	return must(`
		INSERT INTO audit_entries (id, tenant_id, actor, action, entity, time, ip, occurred_at) VALUES
		('seed_audit_1',$1,'user_admin','billing.plan.updated','subscription','2026-08-18T08:00:00Z','127.0.0.1','2026-08-18T08:00:00Z'),
		('seed_audit_2',$1,'user_dispatcher','job.assigned','job:seed_job_1','2026-08-19T10:00:00Z','127.0.0.1','2026-08-19T10:00:00Z')`,
		tenant)
}

// seedDriverSafetyProgram loads fleet safety dashboard + coaching SLA demo data (COMP-07).
func seedDriverSafetyProgram(must seedFn, tenant string, now time.Time) error {
	today := now.UTC().Format("2006-01-02")
	// Scored alerts (today UTC) on vehicles with assigned drivers — one-click coaching + score components.
	if err := must(`
		INSERT INTO alerts (id, tenant_id, severity, type, vehicle_id, status, created_at, resolved_at) VALUES
		('seed_alert_os_1',$1,'warning','overspeed','seed_veh_1','active',$2,NULL),
		('seed_alert_os_2',$1,'warning','overspeed','seed_veh_1','resolved',$3,$4),
		('seed_alert_harsh_1',$1,'critical','harsh_braking','seed_veh_2','active',$5,NULL),
		('seed_alert_os_3',$1,'warning','overspeed','seed_veh_3','active',$6,NULL),
		('seed_alert_os_4',$1,'warning','overspeed','seed_veh_3','active',$7,NULL),
		('seed_alert_os_5',$1,'warning','overspeed','seed_veh_3','resolved',$8,$9),
		('seed_alert_harsh_2',$1,'critical','harsh_braking','seed_veh_3','active',$10,NULL),
		('seed_alert_harsh_3',$1,'critical','harsh_braking','seed_veh_3','active',$11,NULL),
		('seed_alert_idle_s4',$1,'info','idle_timeout','seed_veh_8','resolved',$12,$13),
		('seed_alert_idle_s5',$1,'info','idle_timeout','seed_veh_8','resolved',$14,$15),
		('seed_alert_os_6',$1,'warning','overspeed','seed_veh_8','active',$16,NULL),
		('seed_alert_os_7',$1,'warning','overspeed','seed_veh_8','active',$17,NULL),
		('seed_alert_os_8',$1,'warning','overspeed','seed_veh_8','active',$18,NULL),
		('seed_alert_harsh_4',$1,'critical','harsh_braking','seed_veh_8','active',$19,NULL),
		('seed_alert_harsh_5',$1,'critical','harsh_braking','seed_veh_8','resolved',$20,$21),
		('seed_alert_os_9',$1,'warning','overspeed','seed_veh_6','active',$22,NULL),
		('seed_alert_os_10',$1,'warning','overspeed','seed_veh_6','active',$23,NULL),
		('seed_alert_harsh_6',$1,'critical','harsh_braking','seed_veh_6','active',$24,NULL),
		('seed_alert_harsh_7',$1,'critical','harsh_braking','seed_veh_6','active',$25,NULL),
		('seed_alert_idle_s1',$1,'info','idle_timeout','seed_veh_6','active',$26,NULL),
		('seed_alert_idle_s2',$1,'info','idle_timeout','seed_veh_6','active',$27,NULL),
		('seed_alert_idle_s3',$1,'info','idle_timeout','seed_veh_6','resolved',$28,$29),
		('seed_alert_idle_s6',$1,'info','idle_timeout','seed_veh_6','resolved',$30,$31),
		('seed_alert_idle_s7',$1,'info','idle_timeout','seed_veh_6','resolved',$32,$33)
		ON CONFLICT (id) DO NOTHING`,
		tenant,
		now.Add(-90*time.Minute),                     // os_1
		now.Add(-4*time.Hour), now.Add(-3*time.Hour), // os_2
		now.Add(-70*time.Minute),                     // harsh_1
		now.Add(-3*time.Hour),                        // os_3
		now.Add(-150*time.Minute),                    // os_4
		now.Add(-5*time.Hour), now.Add(-4*time.Hour), // os_5
		now.Add(-80*time.Minute),                         // harsh_2
		now.Add(-100*time.Minute),                        // harsh_3
		now.Add(-2*time.Hour), now.Add(-110*time.Minute), // idle_s4
		now.Add(-160*time.Minute), now.Add(-140*time.Minute), // idle_s5
		now.Add(-45*time.Minute),                     // os_6
		now.Add(-55*time.Minute),                     // os_7
		now.Add(-65*time.Minute),                     // os_8
		now.Add(-75*time.Minute),                     // harsh_4
		now.Add(-6*time.Hour), now.Add(-5*time.Hour), // harsh_5
		now.Add(-40*time.Minute),                     // os_9
		now.Add(-50*time.Minute),                     // os_10
		now.Add(-60*time.Minute),                     // harsh_6
		now.Add(-85*time.Minute),                     // harsh_7
		now.Add(-95*time.Minute),                     // idle_s1
		now.Add(-105*time.Minute),                    // idle_s2
		now.Add(-7*time.Hour), now.Add(-6*time.Hour), // idle_s3
		now.Add(-8*time.Hour), now.Add(-7*time.Hour), // idle_s6
		now.Add(-9*time.Hour), now.Add(-8*time.Hour), // idle_s7
	); err != nil {
		return err
	}

	// Daily scores (locked W4 formula). Bands: excellent / good / fair / poor.
	// drv1 seed_veh_1: 2 os → 16 → 84
	// drv2 seed_veh_2: 1 harsh → 8 → 92
	// drv3 seed_veh_3: 3 os + 2 harsh → 24+16 → 60 (fair, coaching)
	// drv4 seed_veh_8: 3 os + 2 harsh + 2 idle → 24+16+4 → 56 (fair, coaching)
	// drv5 seed_veh_6: 2 os + 2 harsh + 5 idle → 16+16+10 → 58 (fair, coaching)
	// drv6: perfect day → 100
	if err := must(`
		INSERT INTO driver_score_daily (tenant_id, driver_id, score_date, score, components, updated_at) VALUES
		($1,'seed_drv_1',$2::date,84,'{"overspeed":2,"harshBraking":0,"idleTimeout":0,"deduction":16}'::jsonb,$3),
		($1,'seed_drv_2',$2::date,92,'{"overspeed":0,"harshBraking":1,"idleTimeout":0,"deduction":8}'::jsonb,$3),
		($1,'seed_drv_3',$2::date,60,'{"overspeed":3,"harshBraking":2,"idleTimeout":0,"deduction":40}'::jsonb,$3),
		($1,'seed_drv_4',$2::date,56,'{"overspeed":3,"harshBraking":2,"idleTimeout":2,"deduction":44}'::jsonb,$3),
		($1,'seed_drv_5',$2::date,58,'{"overspeed":2,"harshBraking":2,"idleTimeout":5,"deduction":42}'::jsonb,$3),
		($1,'seed_drv_6',$2::date,100,'{"overspeed":0,"harshBraking":0,"idleTimeout":0,"deduction":0}'::jsonb,$3)
		ON CONFLICT (tenant_id, driver_id, score_date) DO UPDATE
		SET score=EXCLUDED.score, components=EXCLUDED.components, updated_at=EXCLUDED.updated_at`,
		tenant, today, now); err != nil {
		return err
	}
	if err := must(`
		UPDATE drivers SET safety = s.score
		FROM driver_score_daily s
		WHERE drivers.tenant_id=$1 AND s.tenant_id=$1 AND s.driver_id=drivers.id AND s.score_date=$2::date
		  AND drivers.id IN ('seed_drv_1','seed_drv_2','seed_drv_3','seed_drv_4','seed_drv_5','seed_drv_6')`,
		tenant, today); err != nil {
		return err
	}

	// Coaching queue with staggered created_at so SLA clocks show ok / due_soon / breached.
	// Acknowledge SLA=24h (due_soon ≤6h remaining); complete SLA=168h (due_soon ≤24h remaining).
	if err := must(`
		INSERT INTO driver_coaching_items (
			id, tenant_id, driver_id, alert_id, score_date, status, notes, created_at, updated_at
		) VALUES
		('seed_dci_breach_ack',$1,'seed_drv_3','seed_alert_os_3',$2::date,'open',
			'Auto-opened: daily score below 70 — acknowledge overdue',$3,$3),
		('seed_dci_due_ack',$1,'seed_drv_4','seed_alert_os_6',$2::date,'open',
			'Auto-opened: daily score below 70 — acknowledge due soon',$4,$4),
		('seed_dci_ok',$1,'seed_drv_5','seed_alert_os_9',$2::date,'open',
			'Auto-opened: daily score below 70',$5,$5),
		('seed_dci_due_complete',$1,'seed_drv_3','seed_alert_harsh_2',NULL,'acknowledged',
			'Follow-up scheduled — complete due soon',$6,$6),
		('seed_dci_breach_complete',$1,'seed_drv_4',NULL,NULL,'acknowledged',
			'Coaching session overdue',$7,$7),
		('seed_dci_done',$1,'seed_drv_1','seed_alert_os_2',NULL,'done',
			'Reviewed overspeed with driver — closed',$8,$8),
		('seed_dci_from_alert',$1,'seed_drv_2','seed_alert_harsh_1',NULL,'open',
			'From alert: harsh_braking',$5,$5)
		ON CONFLICT (id) DO NOTHING`,
		tenant, today,
		now.Add(-30*time.Hour),  // breach acknowledge
		now.Add(-20*time.Hour),  // due_soon acknowledge (~4h left)
		now.Add(-2*time.Hour),   // ok
		now.Add(-150*time.Hour), // complete due_soon (~18h left of 168)
		now.Add(-180*time.Hour), // complete breached
		now.Add(-48*time.Hour),  // done
	); err != nil {
		return err
	}
	return nil
}
