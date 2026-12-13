DROP FUNCTION IF EXISTS GET_LIST_OF_PEOPLE;
CREATE FUNCTION GET_LIST_OF_PEOPLE(_can VARCHAR, _search_term VARCHAR)
RETURNS 
    TABLE(
        id BIGINT,
        name VARCHAR,
        date_of_birth TIMESTAMP
    )
LANGUAGE plpgsql
as
$$
BEGIN
    RETURN QUERY SELECT p.id, p.name, p.date_of_birth FROM people as p
        WHERE p.can = _can AND p.name LIKE '%' || _search_term || '%'
        ORDER BY p.id;
END;
$$;


DROP FUNCTION IF EXISTS ADD_PEOPLE;
CREATE FUNCTION ADD_PEOPLE(
        _can VARCHAR,
        _name VARCHAR, 
        _date_of_birth TIMESTAMP 
    )
RETURNS BIGINT
LANGUAGE plpgsql
as
$$
DECLARE
    return_id BIGINT;
BEGIN
    INSERT INTO people(can, name, date_of_birth) VALUES (_can, _name, _date_of_birth) RETURNING id INTO return_id;
    RETURN return_id;
END;
$$;


DROP FUNCTION IF EXISTS REGISTER_USER;
CREATE FUNCTION REGISTER_USER(
        _can VARCHAR,
        _username VARCHAR,
        _password_hash VARCHAR
    )
RETURNS BIGINT
LANGUAGE plpgsql
as
$$
DECLARE
    return_id BIGINT;
BEGIN
    INSERT INTO users(can, username, password_hash) VALUES (_can, _username, _password_hash) RETURNING id INTO return_id;
    RETURN return_id;
END;
$$;


DROP FUNCTION IF EXISTS GET_USER_BY_USERNAME;
CREATE FUNCTION GET_USER_BY_USERNAME(_username VARCHAR)
RETURNS 
    TABLE(
        can VARCHAR,
        username VARCHAR,
        password_hash VARCHAR
    )
LANGUAGE plpgsql
as
$$
BEGIN
    RETURN QUERY SELECT u.can, u.username, u.password_hash FROM users as u WHERE u.username = _username;
END;
$$;
