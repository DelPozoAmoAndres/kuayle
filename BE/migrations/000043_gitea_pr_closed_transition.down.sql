-- Remove the default rule added by this migration (customized rules are kept).
DELETE FROM gitea_auto_transitions
WHERE event = 'pr_closed'
  AND target_status = 'cancelled'
  AND target_status_id IS NULL;
