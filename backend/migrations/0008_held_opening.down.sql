-- Adding the original key fails atomically if a pending opening needs it.
ALTER TABLE tp_change_sets
    ADD CONSTRAINT tp_change_sets_book_id_fkey FOREIGN KEY (book_id)
        REFERENCES tp_books(book_id) ON DELETE CASCADE,
    DROP COLUMN live_book_id;
