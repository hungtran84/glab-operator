CREATE TABLE orders (
  id serial PRIMARY KEY,
  customer text NOT NULL,
  amount numeric(10,2) NOT NULL
);
INSERT INTO orders (customer, amount) VALUES ('an', 12.50), ('binh', 30.00), ('chi', 7.25);
CREATE ROLE reporter LOGIN PASSWORD 'reporter';
REVOKE ALL ON orders FROM reporter;
