--
-- PostgreSQL database dump
--

\restrict H7ywEgKUghCe4zzRNe9sHSJNiGFoU8m10oYONrAOVApc870Mjoz7xOWMDpHyAn0

-- Dumped from database version 18.6
-- Dumped by pg_dump version 18.6

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: posts; Type: TABLE; Schema: public; Owner: app
--

CREATE TABLE public.posts (
    id uuid DEFAULT uuidv7() NOT NULL,
    author_id uuid NOT NULL,
    body text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT posts_body_check CHECK ((((char_length(body) >= 1) AND (char_length(body) <= 280)) AND (body ~ '\S'::text)))
);


ALTER TABLE public.posts OWNER TO app;

--
-- Name: posts posts_pkey; Type: CONSTRAINT; Schema: public; Owner: app
--

ALTER TABLE ONLY public.posts
    ADD CONSTRAINT posts_pkey PRIMARY KEY (id);


--
-- Name: posts_author_id; Type: INDEX; Schema: public; Owner: app
--

CREATE INDEX posts_author_id ON public.posts USING btree (author_id, id DESC);


--
-- Name: posts posts_author_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: app
--

ALTER TABLE ONLY public.posts
    ADD CONSTRAINT posts_author_id_fkey FOREIGN KEY (author_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: TABLE posts; Type: ACL; Schema: public; Owner: app
--

GRANT SELECT,INSERT,DELETE,UPDATE ON TABLE public.posts TO sns_social;


--
-- PostgreSQL database dump complete
--

\unrestrict H7ywEgKUghCe4zzRNe9sHSJNiGFoU8m10oYONrAOVApc870Mjoz7xOWMDpHyAn0

