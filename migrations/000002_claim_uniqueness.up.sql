CREATE UNIQUE INDEX claims_one_per_user_item
    ON claims (item_id, user_id);