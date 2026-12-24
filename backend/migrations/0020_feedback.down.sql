-- Roll back only an empty installation. Existing submissions require operator review.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM ONLY tp_feedback) OR EXISTS (SELECT 1 FROM ONLY tp_feedback_keys)
       OR EXISTS (SELECT 1 FROM ONLY tp_feedback_withdrawn) OR EXISTS (SELECT 1 FROM ONLY tp_feedback_rate) THEN
        RAISE EXCEPTION 'feedback data present';
    END IF;
END $$;
DROP TABLE tp_feedback_replies, tp_feedback_events, tp_feedback_images,
    tp_feedback_keys, tp_feedback_rate, tp_feedback_withdrawn, tp_feedback;
