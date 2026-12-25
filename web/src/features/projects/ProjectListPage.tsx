import { useState, type SyntheticEvent } from 'react';
import { Link } from 'react-router';
import { createProject, listProjects } from '../../api/projects.ts';
import { ErrorMessage } from '../../components/ErrorMessage.tsx';
import { PageHeading } from '../../components/PageHeading.tsx';
import { useAction } from '../../components/useAction.ts';
import { usePagedList } from '../../components/usePagedList.ts';

export function ProjectListPage() {
  const projects = usePagedList(listProjects);
  const { pending, failure, run } = useAction();
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');

  const onSubmit = (event: SyntheticEvent) => {
    event.preventDefault();
    void run(async () => {
      const created = await createProject({ name, description });
      // The list is newest first.
      projects.setItems((current) => [created, ...current]);
      setName('');
      setDescription('');
    });
  };

  return (
    <>
      <PageHeading>Your projects</PageHeading>
      <form className="panel" onSubmit={onSubmit} aria-label="New project">
        <label>
          Project name
          <input
            required
            pattern=".*\S.*"
            maxLength={100}
            value={name}
            onChange={(event) => setName(event.target.value)}
          />
        </label>
        <label>
          Description (optional)
          <input
            maxLength={2000}
            value={description}
            onChange={(event) => setDescription(event.target.value)}
          />
        </label>
        <ErrorMessage error={failure?.error} />
        <button type="submit" disabled={pending}>
          Create project
        </button>
      </form>

      <ErrorMessage error={projects.error} />
      {projects.error !== null && (
        <button type="button" onClick={projects.retry}>
          Retry
        </button>
      )}
      <ul className="list">
        {projects.items.map((project) => (
          <li key={project.id} className="panel">
            <Link to={`/projects/${project.id}`}>{project.name}</Link>
            <span className="meta">
              {project.role} · {project.shared ? 'shared' : 'private'}
            </span>
            {project.description !== '' && <p>{project.description}</p>}
          </li>
        ))}
      </ul>
      {projects.loading && <p role="status">Loading…</p>}
      {!projects.loading && projects.error === null && projects.items.length === 0 && (
        <p>No projects yet. Create your first one above.</p>
      )}
      {projects.hasMore && !projects.loading && (
        <button type="button" onClick={projects.loadMore}>
          Load more
        </button>
      )}
    </>
  );
}
