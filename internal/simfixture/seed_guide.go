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
	if err := seedBrochureDensity(must, tenant, now, plate); err != nil {
		return err
	}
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

// seedBrochureDensity adds browse-friendly rows so Fleet Control brochure screens are not empty.
func seedBrochureDensity(must seedFn, tenant string, now time.Time, plate map[string]string) error {
	monthStart := time.Date(now.Year(), now.Month(), 1, 8, 0, 0, 0, time.UTC)
	yesterday := now.Add(-24 * time.Hour)

	// Trips with distance — fuel L/100km + trips list + reporting distance.
	if err := must(`
		INSERT INTO trips (id, tenant_id, vehicle_id, driver_id, status, started_at, ended_at, distance_km) VALUES
		('seed_trip_1',$1,$2,'seed_drv_1','completed',$3,$4,186.4),
		('seed_trip_2',$1,$5,'seed_drv_2','completed',$6,$7,142.0),
		('seed_trip_3',$1,$8,'seed_drv_7','completed',$9,$10,64.5),
		('seed_trip_4',$1,$11,'seed_drv_3','completed',$12,$13,98.2),
		('seed_trip_5',$1,$14,'seed_drv_8','completed',$15,$16,210.0),
		('seed_trip_6',$1,$2,'seed_drv_1','completed',$17,$18,55.0),
		('seed_trip_7',$1,$5,'seed_drv_4','active',$19,NULL,12.0),
		('seed_trip_8',$1,$20,'seed_drv_11','completed',$21,$22,48.5)
		ON CONFLICT (id) DO NOTHING`,
		tenant,
		VehDispatch, monthStart.Add(24*time.Hour), monthStart.Add(30*time.Hour),
		VehColdChilled, monthStart.Add(48*time.Hour), monthStart.Add(54*time.Hour),
		VehFieldService, monthStart.Add(72*time.Hour), monthStart.Add(76*time.Hour),
		VehConstruction, monthStart.Add(96*time.Hour), monthStart.Add(102*time.Hour),
		VehRental, monthStart.Add(120*time.Hour), monthStart.Add(130*time.Hour),
		monthStart.Add(140*time.Hour), monthStart.Add(143*time.Hour),
		now.Add(-90*time.Minute),
		VehWasteA, yesterday.Add(-6*time.Hour), yesterday.Add(-3*time.Hour),
	); err != nil {
		return err
	}

	// Job templates + recurring (Templates / Recurring screens).
	if err := must(`
		INSERT INTO job_templates (
			id, tenant_id, name, customer_name, priority, notes, branch_id,
			required_payload_kg, required_license_class, stops_json, active, created_at, updated_at
		) VALUES
		('seed_jtpl_2',$1,'Marjane restock','Marjane Californie','Medium','Weekly grocery restock','seed_br_casa',
		 800,'C',
		 '[{"kind":"pickup","address":"Casablanca DC","lat":33.5892,"lng":-7.6328},{"kind":"delivery","address":"Marjane Californie","lat":33.5550,"lng":-7.6400}]'::jsonb,
		 true,$2,$2),
		('seed_jtpl_3',$1,'Port express','Tanger Med Logistics','High','North corridor express','seed_br_north',
		 1200,'C',
		 '[{"kind":"pickup","address":"Casa DC","lat":33.5892,"lng":-7.6328},{"kind":"delivery","address":"Tanger Med","lat":35.856,"lng":-5.508}]'::jsonb,
		 true,$2,$2),
		('seed_jtpl_4',$1,'School charter spare','Atlas School Services','Low','Charter spare bus','seed_br_casa',
		 0,'D',
		 '[{"kind":"pickup","address":"School Gate","lat":33.5731,"lng":-7.5898},{"kind":"dropoff","address":"Depot Casa","lat":33.5892,"lng":-7.6328}]'::jsonb,
		 true,$2,$2)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO job_recurring_schedules (
			id, tenant_id, template_id, name, interval_days, next_run_at, active, last_run_at, created_at, updated_at
		) VALUES
		('seed_jsch_2',$1,'seed_jtpl_2','Weekly Marjane restock',7,$2,true,$3,$4,$4),
		('seed_jsch_3',$1,'seed_jtpl_3','Twice-weekly port express',3,$5,true,$6,$4,$4)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now.Add(3*24*time.Hour), now.Add(-4*24*time.Hour), now,
		now.Add(2*24*time.Hour), now.Add(-2*24*time.Hour)); err != nil {
		return err
	}

	// Assets trailer park.
	if err := must(`
		INSERT INTO assets (id, tenant_id, name, type, plate, assigned_vehicle, site, status) VALUES
		('seed_ast_3',$1,'Curtain Trailer B','trailer','TR-3088',$2,'Rabat Hub','active'),
		('seed_ast_4',$1,'Fuel Bowser','equipment','FB-1120','','Casablanca DC','active'),
		('seed_ast_5',$1,'Tipper Body 12m³','trailer','TR-4410',$3,'Tanger Med','maintenance'),
		('seed_ast_6',$1,'Mobile Workshop','equipment','MW-2201',$4,'Kenitra Staging','active')
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehSchoolMorning, VehConstruction, VehFieldService); err != nil {
		return err
	}

	// Install sessions — completed + in progress.
	if err := must(`
		INSERT INTO installation_sessions (
			id, tenant_id, device_id, vehicle_id, installer_user_id, status, started_at, finished_at,
			lat, lng, notes, report_key, checklist, created_at, updated_at
		) VALUES
		('seed_ins_2',$1,'seed_dev_2',$2,'user_ops','completed',$3,$4,34.2610,-6.5802,
		 'Cold van install — probe verified','seed/install/report-2.html',
		 '[{"id":"imei","status":"passed"},{"id":"vehicle","status":"passed"},{"id":"assign","status":"passed"},{"id":"comms","status":"passed"},{"id":"gps","status":"passed"},{"id":"ext_power","status":"passed"},{"id":"ignition","status":"passed"},{"id":"photos","status":"passed"},{"id":"notes","status":"passed"},{"id":"result","status":"passed"}]'::jsonb,
		 $3,$4),
		('seed_ins_3',$1,'seed_dev_4',$5,'user_ops','in_progress',$6,NULL,33.9716,-6.8498,
		 'Field van — awaiting ignition confirm','',
		 '[{"id":"imei","status":"passed"},{"id":"vehicle","status":"passed"},{"id":"assign","status":"passed"},{"id":"comms","status":"passed"},{"id":"gps","status":"passed"},{"id":"ext_power","status":"passed"},{"id":"ignition","status":"pending"},{"id":"photos","status":"pending"},{"id":"notes","status":"pending"},{"id":"result","status":"pending"}]'::jsonb,
		 $6,$6),
		('seed_ins_4',$1,'seed_dev_11',$7,'user_ops','failed',$8,$9,33.5892,-7.6328,
		 'Waste truck — external power fail, reschedule','seed/install/report-4.html',
		 '[{"id":"imei","status":"passed"},{"id":"vehicle","status":"passed"},{"id":"assign","status":"passed"},{"id":"comms","status":"failed"},{"id":"gps","status":"passed"},{"id":"ext_power","status":"failed"},{"id":"result","status":"failed"}]'::jsonb,
		 $8,$9)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehColdChilled, now.Add(-12*24*time.Hour), now.Add(-12*24*time.Hour+70*time.Minute),
		VehFieldService, now.Add(-40*time.Minute),
		VehWasteA, now.Add(-20*24*time.Hour), now.Add(-20*24*time.Hour+55*time.Minute)); err != nil {
		return err
	}

	// PM due board — overdue + due-soon WOs + second hour schedule gap.
	if err := must(`
		INSERT INTO work_orders (
			id, tenant_id, vehicle, type, priority, due, assignee, status, cost,
			vendor_id, template_id, approval_status, vehicle_id, invoice_storage_key, invoice_name,
			odometer_due, meter_interval_km, blocks_dispatch, engine_hours_due, meter_interval_hours,
			source_fault_code
		) VALUES
		('seed_wo_4',$1,$2,'Quarterly PM overdue','Medium',$3,'Atlas Garage Casa','overdue','3200 MAD',
		 'seed_mv_1','seed_mt_1','approved',$4,'','',0,12000,false,0,0,''),
		('seed_wo_5',$1,$5,'Reefer calibration due','High',$6,'ColdTech Maroc','due-soon','1500 MAD',
		 'seed_mv_2','seed_mt_2','pending',$7,'','',0,0,false,0,0,''),
		('seed_wo_6',$1,$8,'Oil + filter service','Low',$9,'Atlas Garage Casa','due-soon','900 MAD',
		 'seed_mv_1','seed_mt_1','draft',$10,'','',0,10000,false,0,0,'')
		ON CONFLICT (id) DO NOTHING`,
		tenant,
		plate[VehColdFrozen], now.Add(-5*24*time.Hour).Format("2006-01-02"), VehColdFrozen,
		plate[VehColdChilled], now.Add(4*24*time.Hour).Format("2006-01-02"), VehColdChilled,
		plate[VehRental], now.Add(8*24*time.Hour).Format("2006-01-02"), VehRental); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO work_order_lines (
			id, tenant_id, work_order_id, kind, description, quantity, unit_cost, currency, created_at
		) VALUES
		('seed_wol_5',$1,'seed_wo_4','labour','Quarterly PM labour',4,350,'MAD',$2),
		('seed_wol_6',$1,'seed_wo_5','labour','Probe calibration',2,400,'MAD',$2),
		('seed_wol_7',$1,'seed_wo_6','parts','Oil filter kit',1,220,'MAD',$2)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO maintenance_hour_schedules (
			id, tenant_id, vehicle_id, template_id, next_due_hours, last_service_hours, last_work_order_id, active, created_at, updated_at
		) VALUES
		('seed_mhs_2',$1,$2,'seed_mt_3',7700,7650,'',true,$3,$3)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehChaosOOS, now); err != nil {
		return err
	}

	// Rental: more customers + returned history agreement + blocks for availability.
	if err := must(`
		INSERT INTO rental_customers (
			id, tenant_id, name, email, phone, national_id, license_no, notes, created_at, updated_at
		) VALUES
		('seed_rcu_3',$1,'Hicham Benjelloun','hicham.b@example.ma','+212661300003','CD778899','MA-B-300003','Tourist rental',$2,$2),
		('seed_rcu_4',$1,'Agadir Events SARL','ops@agadirevents.ma','+212528400004','RC-445566','','Seasonal fleet',$2,$2)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now); err != nil {
		return err
	}
	histStart := now.Add(-40 * 24 * time.Hour)
	histEnd := now.Add(-28 * 24 * time.Hour)
	if err := must(`
		INSERT INTO rental_agreements (
			id, tenant_id, customer_id, vehicle_id, rate_plan_id, branch_id, status,
			start_at, end_at, deposit_cents, currency, odo_baseline_km, fuel_baseline, notes, created_at, updated_at
		) VALUES
		('seed_rag_hist',$1,'seed_rcu_1',$2,'seed_rrp_1','seed_br_casa','returned',
		 $3,$4,500000,'MAD',47000,'full','Completed Marrakech weekend — history demo',$5,$5),
		('seed_rag_3',$1,'seed_rcu_3',$6,'seed_rrp_1','seed_br_casa','active',
		 $7,$8,400000,'MAD',88000,'3/4','Active short hire — Agadir',$5,$5)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehSchoolAfternoon, histStart, histEnd, now,
		VehWasteB, now.Add(-2*24*time.Hour), now.Add(5*24*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO rental_checkouts (
			id, tenant_id, agreement_id, checked_out_at, odo_km, fuel_level, photo_keys, signature_key, checklist, notes, created_by, created_at
		) VALUES
		('seed_rco_hist',$1,'seed_rag_hist',$2,47000,'full','["seed/rental/checkout-hist.jpg"]'::jsonb,'seed/rental/checkout-hist-sign.png',
		 '{"body":"ok","tyres":"ok"}'::jsonb,'Weekend checkout','user_dispatcher',$2),
		('seed_rco_3',$1,'seed_rag_3',$3,88000,'3/4','["seed/rental/checkout-3.jpg"]'::jsonb,'seed/rental/checkout-3-sign.png',
		 '{"body":"ok"}'::jsonb,'Agadir short hire','user_dispatcher',$3)
		ON CONFLICT (id) DO NOTHING`,
		tenant, histStart.Add(time.Hour), now.Add(-2*24*time.Hour+time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO rental_returns (
			id, tenant_id, agreement_id, returned_at, odo_km, fuel_level, damage_status, damage_notes,
			photo_keys, signature_key, checklist, notes, created_by, created_at
		) VALUES
		('seed_rrt_hist',$1,'seed_rag_hist',$2,47640,'3/4','none','',
		 '["seed/rental/return-hist.jpg"]'::jsonb,'seed/rental/return-hist-sign.png',
		 '{"body":"ok","interior":"clean"}'::jsonb,'Returned on time','user_dispatcher',$2)
		ON CONFLICT (id) DO NOTHING`,
		tenant, histEnd.Add(-2*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO rental_renter_reviews (
			id, tenant_id, agreement_id, customer_id, vehicle_id, punctuality, cleanliness, communication, vehicle_respect,
			comment, overall_score, created_by, visibility, created_at
		) VALUES
		('seed_rrv_hist',$1,'seed_rag_hist','seed_rcu_1',$2,5,5,5,5,'Excellent weekend hire',5.00,'user_admin','visible',$3)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehSchoolAfternoon, histEnd); err != nil {
		return err
	}
	if err := must(`
		UPDATE rental_customers
		SET review_count=2, completed_agreement_count=2, avg_punctuality=4.50, avg_cleanliness=5.00,
			avg_communication=4.50, avg_vehicle_respect=5.00, avg_overall=4.75, rating_updated_at=$2
		WHERE id='seed_rcu_1' AND tenant_id=$1`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO rental_vehicle_blocks (
			id, tenant_id, vehicle_id, agreement_id, kind, start_at, end_at, notes, created_at
		) VALUES
		('seed_rvb_2',$1,$2,NULL,'maintenance',$3,$4,'Workshop hold — availability demo',$5),
		('seed_rvb_3',$1,$6,'seed_rag_3','reserved',$7,$8,'Active short hire',$5)
		ON CONFLICT (id) DO NOTHING`,
		tenant,
		VehConstruction, now.Add(-24*time.Hour), now.Add(3*24*time.Hour), now,
		VehWasteB, now.Add(-2*24*time.Hour), now.Add(5*24*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO rental_usage_charges (id, tenant_id, agreement_id, kind, label, quantity, unit_cents, amount_cents, currency, meta, created_at) VALUES
		('seed_ruc_hist_1',$1,'seed_rag_hist','base','Base rental',3,45000,135000,'MAD','{}'::jsonb,$2),
		('seed_ruc_hist_2',$1,'seed_rag_hist','excess_km','Extra mileage',12,350,4200,'MAD','{"includedKm":600,"actualKm":612}'::jsonb,$2)
		ON CONFLICT (id) DO NOTHING`,
		tenant, histEnd); err != nil {
		return err
	}

	// Waste: more misses + second completed run for completion reports.
	if err := must(`
		INSERT INTO waste_misses (
			id, tenant_id, run_id, stop_id, route_id, contract_id, run_date, stop_name, seq, reason, vehicle_id, alert_id, created_at
		) VALUES
		('seed_wmiss_2',$1,'seed_wrn_y1','seed_wst_4','seed_wrt_2','seed_wctr_1',$2::date,
		 'Centre stop A',0,'late_service',$3,'',$4),
		('seed_wmiss_3',$1,'seed_wrn_1','seed_wst_3','seed_wrt_1','seed_wctr_1',$5::date,
		 'Anfa corner',2,'access_blocked',$6,'',$7)
		ON CONFLICT (id) DO NOTHING`,
		tenant, yesterday.Format("2006-01-02"), VehWasteB, yesterday.Add(-20*time.Hour),
		now.UTC().Format("2006-01-02"), VehWasteA, now.Add(-30*time.Minute)); err != nil {
		return err
	}

	// Field service presets + proof pack templates.
	if err := must(`
		INSERT INTO field_service_presets (
			id, tenant_id, name, industry, customer_name, priority, notes, branch_id,
			sla_hours, default_window_minutes, stops, active, created_at, updated_at
		) VALUES
		('seed_fsp_2',$1,'HVAC service call','field_service','',
		 'Medium','Commercial HVAC visit','seed_br_casa',4,180,
		 '[{"kind":"service","address":"Technopolis Rabat","lat":33.9716,"lng":-6.8498}]'::jsonb,
		 true,$2,$2),
		('seed_fsp_3',$1,'Pharmacy cold delivery','last_mile','Atlas Pharma',
		 'High','Temperature-controlled last mile','seed_br_casa',3,90,
		 '[{"kind":"pickup","address":"Casa DC","lat":33.5892,"lng":-7.6328},{"kind":"delivery","address":"Rabat Hub","lat":34.0181,"lng":-6.8355}]'::jsonb,
		 true,$2,$2)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO field_service_proof_pack_templates (
			id, tenant_id, name, locale, is_default, include_branding, include_customer,
			include_reference, include_priority, include_pod_notes, include_pod_geo,
			include_summary_pdf, created_at, updated_at
		) VALUES
		('seed_fspt_1',$1,'Standard customer pack','en',true,true,true,true,true,true,false,true,$2,$2),
		('seed_fspt_2',$1,'Pack client (FR)','fr',false,true,true,true,false,true,true,true,$2,$2)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now); err != nil {
		return err
	}

	// School attendance denser + on-time friendly arrivals vs windows.
	if err := must(`
		INSERT INTO school_attendance (
			id, tenant_id, run_id, student_id, stop_id, action, source, note, recorded_at, idempotency_key, created_at
		) VALUES
		('seed_sat_4',$1,'seed_srn_y1','seed_sst_3','seed_ssp_2','board','driver_app','Late to stop',$2,'seed-att-4',$2),
		('seed_sat_5',$1,'seed_srn_y1','seed_sst_2','seed_ssp_4','alight','driver_app','',$3,'seed-att-5',$3),
		('seed_sat_6',$1,'seed_srn_y1','seed_sst_4','seed_ssp_3','board','driver_app','',$4,'seed-att-6',$4),
		('seed_sat_7',$1,'seed_srn_1','seed_sst_1','seed_ssp_1','board','driver_app','Morning board',$5,'seed-att-7',$5),
		('seed_sat_8',$1,'seed_srn_1','seed_sst_2','seed_ssp_1','board','driver_app','',$5,'seed-att-8',$5)
		ON CONFLICT (id) DO NOTHING`,
		tenant,
		yesterday.Add(-23*time.Hour), yesterday.Add(-22*time.Hour), yesterday.Add(-22*time.Hour-30*time.Minute),
		now.Add(-85*time.Minute)); err != nil {
		return err
	}

	// Construction: denser hours + movement.
	if err := must(`
		INSERT INTO construction_hour_ledger (
			id, tenant_id, vehicle_id, day, hours_start, hours_end, delta_hours, source, updated_at
		) VALUES
		('seed_chl_5',$1,$2,$3::date,8360,8385,25,'can',$4),
		('seed_chl_6',$1,$5,$3::date,9060,9085,25,'can',$4),
		('seed_chl_7',$1,$6,$7::date,7610,7635,25,'estimated',$4)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehConstruction, yesterday.Add(-48*time.Hour).Format("2006-01-02"), now,
		VehRental, VehChaosOOS, yesterday.Add(-72*time.Hour).Format("2006-01-02")); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO construction_movement_events (
			id, tenant_id, vehicle_id, worksite_id, geofence_id, assignment_id, kind, status,
			lat, lng, detail, alert_id, dedupe_key, occurred_at, created_at
		) VALUES
		('seed_cme_3',$1,$2,'seed_cx_site_tng','seed_gf_2','seed_cx_asg_1','unauthorized_site_exit','open',
		 $3,$4,'{"note":"Left worksite without ticket"}'::jsonb,'','seed-cme-idle',$5,$5),
		('seed_cme_4',$1,$6,'seed_cx_site_casa','seed_gf_3','seed_cx_asg_2','after_hours_movement','open',
		 $7,$8,'{"note":"Sunday movement"}'::jsonb,'','seed-cme-sunday',$9,$9)
		ON CONFLICT (id) DO NOTHING`,
		tenant, VehConstruction, 35.856, -5.508, now.Add(-8*time.Hour),
		VehChaosOOS, 33.5892, -7.6328, now.Add(-50*time.Hour)); err != nil {
		return err
	}

	// Inbox / notifications denser.
	if err := must(`
		INSERT INTO driver_messages (id, tenant_id, driver_id, body, channel, status, created_by, created_at, job_id, direction, read_at) VALUES
		('seed_msg_4',$1,'seed_drv_11','Skip Anfa if access still blocked — photo the barrier.','inbox','delivered','user_dispatcher',$2,'','to_driver',NULL),
		('seed_msg_5',$1,'seed_drv_3','Site closes at 18:00 — no after-hours movement.','inbox','delivered','user_ops',$3,'','to_driver',NULL),
		('seed_msg_6',$1,'seed_drv_1','Parent reported late pickup yesterday — check attendance.','inbox','read','user_dispatcher',$4,'','to_driver',$5)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now.Add(-15*time.Minute), now.Add(-50*time.Minute), now.Add(-3*time.Hour), now.Add(-2*time.Hour)); err != nil {
		return err
	}
	if err := must(`
		INSERT INTO notifications (id, tenant_id, user_id, channel, title, body, source_type, source_id, read_at, created_at) VALUES
		('seed_notif_3',$1,'user_dispatcher','in_app','Waste miss logged','Anfa corner access blocked','waste_miss','seed_wmiss_3',NULL,$2),
		('seed_notif_4',$1,'user_admin','in_app','Rental overdue','Agreement seed_rag_1 past end + grace','rental','seed_rag_1',NULL,$2),
		('seed_notif_5',$1,'user_ops','in_app','Install in progress','Field van ignition confirm pending','install','seed_ins_3',NULL,$2)
		ON CONFLICT (id) DO NOTHING`,
		tenant, now.Add(-12*time.Minute)); err != nil {
		return err
	}

	// Extra fuel logs aligned to trip distances for efficiency cards.
	if err := must(`
		INSERT INTO fuel_logs (id, tenant_id, vehicle_id, job_id, liters, cost_mad, odometer, receipt_key, notes, logged_by, logged_at) VALUES
		('seed_flog_4',$1,$2,'',72,936,88420,'seed/fuel/receipt-4.jpg','Dispatch van — month top-up','user_dispatcher',$3),
		('seed_flog_5',$1,$4,'',90,1170,49100,'seed/fuel/receipt-5.jpg','Rental unit fill','user_dispatcher',$5),
		('seed_flog_6',$1,$6,'',40,520,55100,'seed/fuel/receipt-6.jpg','Construction site fill','user_ops',$7)
		ON CONFLICT (id) DO NOTHING`,
		tenant,
		VehDispatch, monthStart.Add(32*time.Hour),
		VehRental, monthStart.Add(132*time.Hour),
		VehConstruction, monthStart.Add(104*time.Hour)); err != nil {
		return err
	}

	// Cold-chain series: recent positions with probe attributes (live + charts).
	for i := 0; i < 24; i++ {
		at := now.Add(-time.Duration(23-i) * time.Hour)
		tempChilled := 4.0 + float64(i%5)*0.4
		if i == 20 || i == 21 {
			tempChilled = 10.5 // matches open excursion
		}
		humChilled := 55.0 + float64(i%4)*2
		door := i == 18 || i == 19
		tempFrozen := -17.5 + float64(i%3)*0.3
		humFrozen := 35.0 + float64(i%3)
		idChilled := "seed_pos_cc2_" + at.UTC().Format("2006010215")
		idFrozen := "seed_pos_cc8_" + at.UTC().Format("2006010215")
		if err := must(`
			INSERT INTO positions (
				id, tenant_id, device_id, vehicle_id, lat, lng, speed_kmh, heading, altitude_m, ignition, recorded_at, received_at, attributes
			) VALUES
			($1,$2,'seed_dev_2',$3,$4,$5,$6,90,40,true,$7,$7,
			 jsonb_build_object('temp_c',$8::float8,'humidity_pct',$9::float8,'door_open',$10::bool)),
			($11,$2,'seed_dev_8',$12,$13,$14,$15,180,35,true,$7,$7,
			 jsonb_build_object('temp_c',$16::float8,'humidity_pct',$17::float8,'door_open',false))
			ON CONFLICT (id, recorded_at) DO NOTHING`,
			idChilled, tenant, VehColdChilled, PlaceKenitra[0]+float64(i)*0.001, PlaceKenitra[1]-float64(i)*0.0005,
			30.0+float64(i%8), at, tempChilled, humChilled, door,
			idFrozen, VehColdFrozen, PlaceAgadir[0]+float64(i)*0.0008, PlaceAgadir[1]+float64(i)*0.0004,
			25.0+float64(i%6), tempFrozen, humFrozen,
		); err != nil {
			return err
		}
	}

	// Freshen live map: online presence + mixed motion so screenshots are not all-offline.
	// Extend stale_after so MarkStale worker does not flip the fleet offline during capture (~5–10m).
	if err := must(`
		UPDATE vehicle_current_state vcs SET
			presence = 'online',
			stale_after = INTERVAL '30 minutes',
			motion = CASE
				WHEN vcs.vehicle_id = $2 THEN 'moving'
				WHEN vcs.vehicle_id = $3 THEN 'moving'
				WHEN vcs.vehicle_id = $4 THEN 'idling'
				WHEN vcs.vehicle_id = $5 THEN 'moving'
				WHEN vcs.vehicle_id = $6 THEN 'parked'
				WHEN vcs.vehicle_id = $7 THEN 'parked'
				ELSE 'moving'
			END,
			speed_kmh = CASE
				WHEN vcs.vehicle_id = $6 THEN 0
				WHEN vcs.vehicle_id = $7 THEN 0
				WHEN vcs.vehicle_id = $4 THEN 2
				ELSE 48 + (ABS(HASHTEXT(vcs.vehicle_id)) % 40)
			END,
			ignition = true,
			last_event_at = $8,
			last_position_at = $8,
			last_online_at = $8,
			updated_at = $8,
			temp_updated_at = CASE WHEN vcs.temp_c IS NOT NULL THEN $8 ELSE vcs.temp_updated_at END,
			humidity_updated_at = CASE WHEN vcs.humidity_pct IS NOT NULL THEN $8 ELSE vcs.humidity_updated_at END,
			door_open_updated_at = CASE WHEN vcs.door_open IS NOT NULL THEN $8 ELSE vcs.door_open_updated_at END
		WHERE vcs.tenant_id = $1`,
		tenant, VehDispatch, VehColdChilled, VehConstruction, VehFieldService, VehChaosOOS, VehRental, now); err != nil {
		return err
	}
	if err := must(`
		UPDATE vehicles SET status = CASE
			WHEN id = $2 THEN 'maintenance'
			WHEN id = $3 THEN 'parked'
			WHEN id = $4 THEN 'idling'
			ELSE 'moving'
		END, updated_at = $5
		WHERE tenant_id = $1 AND deleted_at IS NULL`,
		tenant, VehChaosOOS, VehRental, VehConstruction, now); err != nil {
		return err
	}

	_ = plate
	return nil
}
