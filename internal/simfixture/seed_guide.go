package simfixture

import "time"

// seedGuideFixtures fills remaining Fleet Control menus for product-guide screenshots.
// Skips usage-generated surfaces (trips from telemetry). Safe to re-run after Wipe.
func seedGuideFixtures(must seedFn, tenant string, now time.Time, plate map[string]string) error {
	runDate := now.UTC().Format("2006-01-02")
	yesterday := now.Add(-24 * time.Hour).UTC().Format("2006-01-02")

	// Exceptions: pending stop already past window_end.
	if err := must(`
		UPDATE job_stops SET window_end=$2, window_start=$3, eta_at=$3, status='pending'
		WHERE id='seed_jstop_3' AND tenant_id=$1`,
		tenant, now.Add(-90*time.Minute), now.Add(-3*time.Hour)); err != nil {
		return err
	}

	// People depth — training / incidents / docs beyond the primary pair.
	if err := must(`
		INSERT INTO driver_documents (
			id, tenant_id, driver_id, kind, label, expiry, storage_key, original_name, mime_type, size_bytes, notes, created_at
		) VALUES
		('seed_ddoc_3',$1,'seed_drv_3','license','Driver licence','2026-09-01','seed/driver/licence-karim.pdf','licence-karim.pdf','application/pdf',9216,'Expiring soon',$2),
		('seed_ddoc_4',$1,'seed_drv_4','license','Driver licence','2027-11-30','seed/driver/licence-omar.pdf','licence-omar.pdf','application/pdf',8704,'Category C',$2),
		('seed_ddoc_5',$1,'seed_drv_7','medical','Medical certificate','2027-02-28','seed/driver/medical-hassan.pdf','medical-hassan.pdf','application/pdf',6144,'Field tech fitness',$2)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO driver_training (
			id, tenant_id, driver_id, course_name, provider, completed_at, expires_at, notes, created_at, updated_at
		) VALUES
		('seed_dtr_3',$1,'seed_drv_3','Heavy equipment safety','Atlas Heavy Academy','2026-04-10','2027-04-10','Construction vertical',$2,$2),
		('seed_dtr_4',$1,'seed_drv_7','Customer site etiquette','Atlas Academy','2026-07-01','2027-07-01','Field service',$2,$2),
		('seed_dtr_5',$1,'seed_drv_11','Municipal collection SOP','Casa Municipality','2026-03-15','2027-03-15','Waste routes',$2,$2)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO driver_incidents (
			id, tenant_id, driver_id, occurred_at, severity, category, description, status, notes, created_at, updated_at
		) VALUES
		('seed_dinc_2',$1,'seed_drv_5','2026-08-02T14:20:00Z','high','harsh_braking','Multiple harsh events near Ain Sebaa','open','Awaiting coaching',$2,$2),
		('seed_dinc_3',$1,'seed_drv_4','2026-06-11T08:05:00Z','low','idle','Extended idle at Agadir yard','closed','Discussed with driver',$2,$2)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now); err != nil {
		return err
	}

	// Rental overdue (active agreement past end + grace) + stolen case on a second agreement.
	if err := must(`
		UPDATE rental_agreements
		SET end_at=$2, overdue_grace_minutes=60, status='active', notes='Overdue — Marrakech tourist rental'
		WHERE id='seed_rag_1' AND tenant_id=$1`,
		tenant, now.Add(-6*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO rental_agreements (
			id, tenant_id, customer_id, vehicle_id, rate_plan_id, branch_id, status,
			start_at, end_at, deposit_cents, currency, odo_baseline_km, fuel_baseline, notes, created_at, updated_at
		) VALUES
		('seed_rag_stolen',$1,'seed_rcu_2',$2,'seed_rrp_2','seed_br_casa','active',
		 $3,$4,1500000,'MAD',210400,'full','Declared stolen — police case open',$5,$5)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehChaosOOS, now.Add(-10*24*time.Hour), now.Add(20*24*time.Hour), now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO immobilize_requests (
			id, tenant_id, vehicle_id, agreement_id, reason, status,
			requester_user_id, speed_kmh_at_request, command_stubbed, created_at, updated_at
		) VALUES
		('seed_imm_1',$1,$2,'seed_rag_1','Rental overdue — soft stop for recovery','pending_approval',
		 'user_dispatcher',0,false,$3,$3),
		('seed_imm_2',$1,$4,'seed_rag_stolen','Stolen vehicle declared — immobilize approved','acked',
		 'user_admin',0,true,$5,$5)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehRental, now.Add(-2*time.Hour), VehChaosOOS, now.Add(-5*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		UPDATE immobilize_requests
		SET approver_user_id='user_admin', approved_at=$2, acked_at=$3, command_id='cmd-imm-stolen-1'
		WHERE id='seed_imm_2' AND tenant_id=$1`,
		tenant, now.Add(-4*time.Hour), now.Add(-3*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO rental_stolen_cases (
			id, tenant_id, agreement_id, vehicle_id, customer_id, status, notes, police_ref,
			immobilize_request_id, declared_by, declared_at, created_at, updated_at
		) VALUES
		('seed_rsc_1',$1,'seed_rag_stolen',$2,'seed_rcu_2','open',
		 'Customer reported theft near Casa Port. Plate flagged with police.',
		 'PV-2026-88421','seed_imm_2','user_dispatcher',$3,$3,$3)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehChaosOOS, now.Add(-5*time.Hour)); err != nil {
		return err
	}

	// Cold-chain excursions + compliance export evidence.
	if err := must(`
		INSERT INTO coldchain_excursions (
			id, tenant_id, vehicle_id, channel_id, channel_key, status,
			min_observed, max_observed, threshold_min, threshold_max,
			started_at, opened_at, ended_at, acked_at, acked_by, alert_id, created_at, updated_at
		) VALUES
		('seed_cc_ex_open',$1,$2,'seed_cc_ch_temp_2','temp_c','open',
		 9.2,11.4,2,8,$3,$3,NULL,NULL,'','',$3,$3),
		('seed_cc_ex_closed',$1,$4,'seed_cc_ch_temp_8','temp_c','closed',
		 -12.0,-11.1,-20,-15,$5,$5,$6,$6,'user_ops','',$5,$6)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehColdChilled, now.Add(-45*time.Minute),
		VehColdFrozen, now.Add(-26*time.Hour), now.Add(-24*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO alerts (id, tenant_id, severity, type, vehicle_id, status, notes, created_at, resolved_at) VALUES
		('seed_alert_cc_1',$1,'critical','temp_excursion',$2,'active','Chilled cargo above 8°C',$3,NULL)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehColdChilled, now.Add(-40*time.Minute)); err != nil {
		return err
	}
	if err := must(`
		UPDATE coldchain_excursions SET alert_id='seed_alert_cc_1'
		WHERE id='seed_cc_ex_open' AND tenant_id=$1`, tenant); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO coldchain_compliance_exports (
			id, tenant_id, from_at, to_at, vehicle_id, format, created_by, excursion_count, calibration_count, created_at
		) VALUES
		('seed_cc_exp_1',$1,$2,$3,'',$4,'user_admin',2,2,$5)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now.Add(-7*24*time.Hour), now, "csv", now.Add(-2*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO coldchain_export_rows (export_id, excursion_id) VALUES
		('seed_cc_exp_1','seed_cc_ex_closed'),
		('seed_cc_exp_1','seed_cc_ex_open')
		ON CONFLICT DO NOTHING`); err != nil {
		return err
	}

	// Waste today's runs + miss from yesterday incomplete route.
	if err := must(`
		INSERT INTO waste_runs (
			id, tenant_id, route_id, vehicle_id, driver_id, run_date, status,
			started_at, completed_at, notes, created_at, updated_at
		) VALUES
		('seed_wrn_1',$1,'seed_wrt_1',$2,'seed_drv_11',$3::date,'in_progress',$4,NULL,'Morning municipal in progress',$4,$4),
		('seed_wrn_2',$1,'seed_wrt_2',$5,'seed_drv_6',$3::date,'scheduled',NULL,NULL,'Centre loop ready',$6,$6),
		('seed_wrn_y1',$1,'seed_wrt_2',$5,'seed_drv_6',$7::date,'completed',$8,$9,'Yesterday — one stop missed',$8,$9)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehWasteA, runDate, now.Add(-2*time.Hour), VehWasteB, now,
		yesterday, now.Add(-28*time.Hour), now.Add(-22*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO waste_run_stops (
			run_id, stop_id, tenant_id, seq, name, geofence_id, lat, lng, radius_m, status, serviced_at, skipped_at, verify_method
		) VALUES
		('seed_wrn_1','seed_wst_1',$1,0,'Ain Sebaa bin cluster','seed_gf_stop_waste_1',$2,$3,60,'serviced',$4,NULL,'dwell'),
		('seed_wrn_1','seed_wst_2',$1,1,'Maarif residential','seed_gf_stop_waste_2',$5,$6,60,'pending',NULL,NULL,''),
		('seed_wrn_1','seed_wst_3',$1,2,'Anfa corner','seed_gf_stop_waste_3',$7,$8,60,'pending',NULL,NULL,''),
		('seed_wrn_2','seed_wst_4',$1,0,'Centre stop A','seed_gf_stop_calif',$9,$10,80,'pending',NULL,NULL,''),
		('seed_wrn_2','seed_wst_5',$1,1,'Centre stop B','seed_gf_stop_sidi',$11,$12,80,'pending',NULL,NULL,''),
		('seed_wrn_y1','seed_wst_4',$1,0,'Centre stop A','seed_gf_stop_calif',$9,$10,80,'serviced',$13,NULL,'confirm'),
		('seed_wrn_y1','seed_wst_5',$1,1,'Centre stop B','seed_gf_stop_sidi',$11,$12,80,'skipped',NULL,$14,'')
		ON CONFLICT DO NOTHING`,
		tenant,
		PlaceCasaDC[0]+0.008, PlaceCasaDC[1]-0.006, now.Add(-90*time.Minute),
		PlaceCasaCentre[0]-0.01, PlaceCasaCentre[1]-0.01,
		PlaceAnfa[0], PlaceAnfa[1],
		PlaceMarjaneCalifornie[0], PlaceMarjaneCalifornie[1],
		PlaceSidiMaarouf[0], PlaceSidiMaarouf[1],
		now.Add(-26*time.Hour), now.Add(-22*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO waste_misses (
			id, tenant_id, run_id, stop_id, route_id, contract_id, run_date, stop_name, seq, reason, vehicle_id, alert_id, created_at
		) VALUES
		('seed_wmiss_1',$1,'seed_wrn_y1','seed_wst_5','seed_wrt_2','seed_wctr_1',$2::date,
		 'Centre stop B',1,'pending_at_complete',$3,'',$4)
		ON CONFLICT (id) DO NOTHING`,
		tenant, yesterday, VehWasteB, now.Add(-22*time.Hour)); err != nil {
		return err
	}

	// Field service board + SLA report + proof-pack eligible job.
	fsStart := time.Date(now.Year(), now.Month(), now.Day(), 8, 0, 0, 0, time.UTC)
	fsEnd := fsStart.Add(4 * time.Hour)
	if err := must(`
		INSERT INTO jobs (
			id, tenant_id, reference, customer_name, priority, status, vehicle_id, driver_id, asset_id,
			scheduled_start, scheduled_end, notes, created_by, updated_at, branch_id,
			template_id, required_payload_kg, required_license_class, quoted_revenue
		) VALUES
		('seed_job_fs_1',$1,'FS-SEED-001','Marjane Californie','High','in_progress',$2,'seed_drv_7','',
		 $3,$4,'Urgent fridge repair — field service seed','user_dispatcher',$5,'seed_br_casa',
		 '',0,'B',650),
		('seed_job_fs_2',$1,'FS-SEED-002','Atlas Pharma Rabat','Medium','completed',$2,'seed_drv_7','',
		 $6,$7,'Completed with POD — proof pack demo','user_dispatcher',$5,'seed_br_casa',
		 '',0,'B',420)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehFieldService, fsStart, fsEnd, now,
		fsStart.Add(-26*time.Hour), fsStart.Add(-22*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO job_stops (
			id, tenant_id, job_id, seq, kind, site_id, address, lat, lng, window_start, window_end, status, eta_at, geofence_id, late_notified
		) VALUES
		('seed_jstop_fs_1',$1,'seed_job_fs_1',0,'service','','Marjane Californie',33.5550,-7.6400,$2,$3,'arrived',$2,'seed_gf_stop_calif',false),
		('seed_jstop_fs_2',$1,'seed_job_fs_2',0,'service','seed_site_3','Rabat Hub',34.0181,-6.8355,$4,$5,'completed',$4,'seed_gf_stop_rabat',false)
		ON CONFLICT (id) DO NOTHING`,
		tenant, fsStart, fsEnd, fsStart.Add(-26*time.Hour), fsStart.Add(-22*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO field_service_job_ext (
			job_id, tenant_id, preset_id, sla_due_at, customer_ref,
			service_window_start, service_window_end, priority, created_at, updated_at
		) VALUES
		('seed_job_fs_1',$1,'seed_fsp_sla',$2,'MJ-CAL-8841',$3,$4,'High',$5,$5),
		('seed_job_fs_2',$1,'seed_fsp_1',$6,'APH-RBA-2201',$7,$8,'Medium',$5,$5)
		ON CONFLICT (job_id) DO NOTHING`,
		tenant,
		now.Add(-30*time.Minute), fsStart, fsEnd, now,
		fsStart.Add(-20*time.Hour), fsStart.Add(-26*time.Hour), fsStart.Add(-22*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO job_pods (
			id, tenant_id, job_id, stop_id, signed_by, notes, photo_key, signature_key, lat, lng, captured_at, captured_by
		) VALUES
		('seed_jpod_fs_1',$1,'seed_job_fs_2','seed_jstop_fs_2','Pharmacist on duty','Unit sealed and signed',
		 'seed/pod/fs-photo.jpg','seed/pod/fs-sign.png',34.0181,-6.8355,$2,'user_driver')
		ON CONFLICT (id) DO NOTHING`,
		tenant, fsStart.Add(-22*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO field_service_sla_events (
			id, tenant_id, job_id, kind, sla_due_at, alert_id, dedupe_key, occurred_at, created_at
		) VALUES
		('seed_fse_1',$1,'seed_job_fs_1','breached',$2,'','seed-fs-breach-1',$3,$3),
		('seed_fse_2',$1,'seed_job_fs_2','rescued',$4,'','seed-fs-rescue-1',$5,$5)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now.Add(-30*time.Minute), now.Add(-25*time.Minute),
		fsStart.Add(-20*time.Hour), fsStart.Add(-21*time.Hour)); err != nil {
		return err
	}

	// Construction utilization + movement board.
	if err := must(`
		INSERT INTO construction_hour_ledger (
			id, tenant_id, vehicle_id, day, hours_start, hours_end, delta_hours, source, updated_at
		) VALUES
		('seed_chl_1',$1,$2,$3::date,8400,8420,20,'can',$4),
		('seed_chl_2',$1,$2,$5::date,8385,8400,15,'can',$4),
		('seed_chl_3',$1,$6,$3::date,9085,9100,15,'can',$4),
		('seed_chl_4',$1,$7,$3::date,7635,7650,15,'estimated',$4)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehConstruction, runDate, now, yesterday, VehRental, VehChaosOOS); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO construction_movement_events (
			id, tenant_id, vehicle_id, worksite_id, geofence_id, assignment_id, kind, status,
			lat, lng, detail, alert_id, dedupe_key, occurred_at, created_at
		) VALUES
		('seed_cme_1',$1,$2,'seed_cx_site_tng','seed_gf_2','seed_cx_asg_1','after_hours_movement','open',
		 $3,$4,'{"note":"Moved after 18:00 site close"}'::jsonb,'','seed-cme-after-hours',$5,$5),
		('seed_cme_2',$1,$6,'seed_cx_site_casa','seed_gf_3','seed_cx_asg_2','unauthorized_site_exit','acked',
		 $7,$8,'{"note":"Left yard without ticket"}'::jsonb,'','seed-cme-exit',$9,$9)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehConstruction, PlaceTangierMed[0], PlaceTangierMed[1], now.Add(-3*time.Hour),
		VehChaosOOS, PlaceCasaDC[0], PlaceCasaDC[1], now.Add(-30*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		UPDATE construction_movement_events
		SET acked_at=$2, acked_by='user_ops'
		WHERE id='seed_cme_2' AND tenant_id=$1`,
		tenant, now.Add(-28*time.Hour)); err != nil {
		return err
	}

	// School afternoon stops + safety alerts + richer invite list.
	if err := must(`
		INSERT INTO school_stops (
			id, tenant_id, route_id, seq, name, site_id, lat, lng, window_start, window_end,
			geofence_id, radius_m, notes, created_at, updated_at
		) VALUES
		('seed_ssp_a1',$1,'seed_srt_3',0,'School Gate','',$2,$3,'16:00','16:10','',50,'',$6,$6),
		('seed_ssp_a2',$1,'seed_srt_3',1,'Anfa Corner','',$4,$5,'16:20','16:30','',50,'',$6,$6),
		('seed_ssp_a3',$1,'seed_srt_3',2,'Californie Stop','',$7,$8,'16:35','16:45','seed_gf_stop_calif',60,'',$6,$6),
		('seed_ssp_a4',$1,'seed_srt_3',3,'Depot Casa','seed_site_1',$9,$10,'16:55','17:05','',80,'',$6,$6)
		ON CONFLICT (id) DO NOTHING`,
		tenant,
		PlaceSchoolGate[0], PlaceSchoolGate[1],
		PlaceAnfa[0], PlaceAnfa[1], now,
		PlaceMarjaneCalifornie[0], PlaceMarjaneCalifornie[1],
		PlaceCasaCentre[0], PlaceCasaCentre[1]); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_stop_passengers (stop_id, tenant_id, student_id) VALUES
		('seed_ssp_a1',$1,'seed_sst_1'),
		('seed_ssp_a1',$1,'seed_sst_2'),
		('seed_ssp_a2',$1,'seed_sst_3'),
		('seed_ssp_a3',$1,'seed_sst_4')
		ON CONFLICT DO NOTHING`, tenant); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO school_run_stops (run_id, stop_id, tenant_id, seq, status, arrived_at, departed_at) VALUES
		('seed_srn_2','seed_ssp_a1',$1,0,'pending',NULL,NULL),
		('seed_srn_2','seed_ssp_a2',$1,1,'pending',NULL,NULL),
		('seed_srn_2','seed_ssp_a3',$1,2,'pending',NULL,NULL),
		('seed_srn_2','seed_ssp_a4',$1,3,'pending',NULL,NULL)
		ON CONFLICT DO NOTHING`, tenant); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO alerts (id, tenant_id, severity, type, vehicle_id, status, notes, created_at, lat, lng) VALUES
		('seed_alert_sch_sos',$1,'critical','school_sos',$2,'active','Driver SOS on morning route',$3,$4,$5),
		('seed_alert_sch_late',$1,'warning','school_run_late',$2,'active','Running behind window at Anfa',$6,$7,$8),
		('seed_alert_sch_miss',$1,'warning','school_missed_pickup',$2,'resolved','Student not at Californie stop',$9,$10,$11)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehSchoolMorning,
		now.Add(-25*time.Minute), PlaceAnfa[0], PlaceAnfa[1],
		now.Add(-55*time.Minute), PlaceAnfa[0], PlaceAnfa[1],
		now.Add(-26*time.Hour), PlaceMarjaneCalifornie[0], PlaceMarjaneCalifornie[1]); err != nil {
		return err
	}
	if err := must(`
		UPDATE school_runs SET sos_alert_id='seed_alert_sch_sos', notes='Morning route — SOS raised near Anfa'
		WHERE id='seed_srn_1' AND tenant_id=$1`, tenant); err != nil {
		return err
	}

	// Governance break-glass + retention + export + DLQ (admin menus).
	if err := must(`
		INSERT INTO break_glass_grants (
			id, tenant_id, target_user_id, granted_by_user_id, reason, status,
			starts_at, expires_at, revoked_at, revoked_by_user_id, created_at, updated_at
		) VALUES
		('seed_bg_active',$1,'user_ops','user_admin','Vendor outage — temporary Admin for ticket triage','active',
		 $2,$3,NULL,'',$2,$2),
		('seed_bg_revoked',$1,'user_viewer','user_admin','Mis-click grant during training','revoked',
		 $4,$5,$6,'user_admin',$4,$6),
		('seed_bg_expired',$1,'user_dispatcher','user_admin','Weekend on-call elevation','expired',
		 $7,$8,NULL,'',$7,$8)
		ON CONFLICT (id) DO NOTHING`,
		tenant,
		now.Add(-20*time.Minute), now.Add(40*time.Minute),
		now.Add(-3*24*time.Hour), now.Add(-3*24*time.Hour+time.Hour), now.Add(-3*24*time.Hour+30*time.Minute),
		now.Add(-2*24*time.Hour), now.Add(-2*24*time.Hour+90*time.Minute)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO tenant_retention_settings (tenant_id, retention_days, legal_hold, updated_at)
		VALUES ($1,180,false,$2)
		ON CONFLICT (tenant_id) DO UPDATE SET retention_days=180, legal_hold=false, updated_at=EXCLUDED.updated_at`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO export_jobs (id, tenant_id, resource, format, filters, status, file_name, error, created_at, ready_at)
		VALUES
		('seed_export_1',$1,'vehicles','csv','{"branchId":"seed_br_casa"}'::jsonb,'ready','atlas-vehicles.csv','',$2,$3),
		('seed_export_2',$1,'drivers','csv','{}'::jsonb,'ready','atlas-drivers.csv','',$4,$5)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now.Add(-6*time.Hour), now.Add(-6*time.Hour+2*time.Minute),
		now.Add(-90*time.Minute), now.Add(-88*time.Minute)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO event_dlq (
			id, tenant_id, payload, reason, attempts, status, consumer_name,
			kafka_topic, kafka_partition, kafka_offset, created_at
		) VALUES
		('seed_dlq_1',$1,'{"type":"alert.created","alertId":"seed_alert_cc_1"}'::jsonb,
		 'downstream webhook 502','3','pending','webhook-deliver',
		 'ostoul.alerts',0,12041,$2),
		('seed_dlq_2',$1,'{"type":"job.status_changed","jobId":"seed_job_1"}'::jsonb,
		 'poison message — schema mismatch','5','discarded','dispatch-projector',
		 'ostoul.jobs',1,8842,$3)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now.Add(-40*time.Minute), now.Add(-2*24*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		UPDATE event_dlq SET resolved_at=$2 WHERE id='seed_dlq_2' AND tenant_id=$1`,
		tenant, now.Add(-2*24*time.Hour+time.Hour)); err != nil {
		return err
	}

	// Extra fuel log + inbox message for denser Fleet / Live screenshots.
	if err := must(`
		INSERT INTO fuel_logs (id, tenant_id, vehicle_id, job_id, liters, cost_mad, odometer, receipt_key, notes, logged_by, logged_at) VALUES
		('seed_flog_2',$1,$2,'',55,715,87240,'seed/fuel/receipt-2.jpg','Kenitra top-up','user_dispatcher',$3),
		('seed_flog_3',$1,$4,'seed_job_fs_1',38,494,54410,'seed/fuel/receipt-3.jpg','Before field call','user_dispatcher',$5)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehColdChilled, now.Add(-10*time.Hour), VehFieldService, now.Add(-4*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO driver_messages (id, tenant_id, driver_id, body, channel, status, created_by, created_at, job_id, direction, read_at) VALUES
		('seed_msg_2',$1,'seed_drv_7','Customer will meet you at loading dock B.','inbox','delivered','user_dispatcher',$2,'seed_job_fs_1','to_driver',NULL),
		('seed_msg_3',$1,'seed_drv_1','Gate code is 4419 — confirm when loaded.','inbox','read','user_dispatcher',$3,'seed_job_1','to_driver',$4)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now.Add(-35*time.Minute), now.Add(-80*time.Minute), now.Add(-70*time.Minute)); err != nil {
		return err
	}

	_ = plate
	t1 := now.Add(-20 * time.Minute).UTC().Format(time.RFC3339)
	t2 := now.Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	t3 := now.Add(-6 * time.Hour).UTC().Format(time.RFC3339)
	return must(`
		INSERT INTO audit_entries (id, tenant_id, actor, action, entity, time, ip, occurred_at) VALUES
		('seed_audit_3',$1,'user_admin','governance.break_glass.create','break_glass:seed_bg_active',$2,'127.0.0.1',$3::timestamptz),
		('seed_audit_4',$1,'user_dispatcher','immobilize.request.create','immobilize:seed_imm_1',$4,'127.0.0.1',$5::timestamptz),
		('seed_audit_5',$1,'user_admin','export.created','export:seed_export_1',$6,'127.0.0.1',$7::timestamptz)
		ON CONFLICT (id) DO NOTHING`,
		tenant, t1, t1, t2, t2, t3, t3)
}
