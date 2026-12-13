-- Signatures are dropped explicitly: the old single-user versions take different arguments and would otherwise linger as overloads.
-- +goose Up
DROP FUNCTION IF EXISTS get_list_of_people(VARCHAR);
DROP FUNCTION IF EXISTS get_list_of_people(VARCHAR, VARCHAR);
DROP FUNCTION IF EXISTS add_people(VARCHAR, TIMESTAMP);
DROP FUNCTION IF EXISTS add_people(VARCHAR, VARCHAR, TIMESTAMP);
DROP FUNCTION IF EXISTS register_user(VARCHAR, VARCHAR, VARCHAR);
DROP FUNCTION IF EXISTS get_user_by_username(VARCHAR);

-- +goose StatementBegin
CREATE FUNCTION get_list_of_people(_can VARCHAR, _search_term VARCHAR)
RETURNS TABLE(id BIGINT, name VARCHAR, date_of_birth TIMESTAMP)
LANGUAGE plpgsql
AS $$
BEGIN
    RETURN QUERY SELECT p.id, p.name, p.date_of_birth FROM people AS p
        WHERE p.can = _can AND p.name LIKE '%' || _search_term || '%'
        ORDER BY p.id;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION add_people(_can VARCHAR, _name VARCHAR, _date_of_birth TIMESTAMP)
RETURNS BIGINT
LANGUAGE plpgsql
AS $$
DECLARE
    return_id BIGINT;
BEGIN
    INSERT INTO people(can, name, date_of_birth) VALUES (_can, _name, _date_of_birth) RETURNING id INTO return_id;
    RETURN return_id;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION register_user(_can VARCHAR, _username VARCHAR, _password_hash VARCHAR)
RETURNS BIGINT
LANGUAGE plpgsql
AS $$
DECLARE
    return_id BIGINT;
BEGIN
    INSERT INTO users(can, username, password_hash) VALUES (_can, _username, _password_hash) RETURNING id INTO return_id;
    RETURN return_id;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION get_user_by_username(_username VARCHAR)
RETURNS TABLE(can VARCHAR, username VARCHAR, password_hash VARCHAR)
LANGUAGE plpgsql
AS $$
BEGIN
    RETURN QUERY SELECT u.can, u.username, u.password_hash FROM users AS u WHERE u.username = _username;
END;
$$;
-- +goose StatementEnd
